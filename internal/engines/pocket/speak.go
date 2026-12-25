package pocket

import (
	"context"
	"errors"
	"math"

	"github.com/ethanpil/teeter-totter/internal/ort"
)

// part is a stretch of text to speak in one go.
type part struct {
	voice  *ort.State // after listening to the voice; only read
	text   embedding
	limits limits
	noise  func([]float32) // fills in random numbers
	steps  int             // of the flow
}

// limits decides when a part ends.
type limits struct {
	threshold float64 // the network has finished when its answer is above this
	shortest  int     // frames before which that does not count
	tail      int     // frames to go on after it
	longest   int     // frames to stop at in any case
}

// speak makes the sound of a part frame by frame. ended tells whether the
// network found the end by itself.
func (m *model) speak(ctx context.Context, p part, emit func(pcm []float32) error) (ended bool, err error) {
	if err := m.spoken.CopyFrom(p.voice); err != nil {
		return false, err
	}
	if err := m.listen(ctx, m.spoken, p.text); err != nil {
		return false, err
	}
	sound, err := m.newPlayer(emit)
	if err != nil {
		return false, err
	}
	w, err := m.newWriter()
	if err != nil {
		return false, err
	}
	defer w.free()
	endAt := math.MaxInt
	for count := 0; count < p.limits.longest; count++ {
		if err := w.think(ctx); err != nil {
			return false, err
		}
		if endAt == math.MaxInt && float64(w.answer[0]) > p.limits.threshold && count >= p.limits.shortest {
			endAt = count + p.limits.tail
		}
		if count >= endAt {
			return true, sound.flush(ctx)
		}
		p.noise(w.noise)
		if err := w.makeFrame(ctx, p.steps); err != nil {
			return false, err
		}
		if err := sound.add(ctx, w.frame); err != nil {
			return false, err
		}
	}
	return false, sound.flush(ctx)
}

// writer makes one frame after another. Its tensors lie over the slices below
// and are used again and again.
type writer struct {
	m      *model
	frame  []float32 // the last one made, which the network continues
	answer []float32 // how sure the network is that it has finished
	noise  []float32 // becomes the next frame
	change []float32 // what the flow makes of it
	from   []float32 // start and end of a step of the flow, 0 to 1
	to     []float32

	speechIn, speechOut []ort.Value
	flowIn, flowOut     []ort.Value
	owned               []ort.Value
	err                 error
}

func (m *model) newWriter() (*writer, error) {
	conditioning := m.speech.Output("conditioning")
	width := m.speech.Outputs[conditioning].Dims[1]
	size := int64(m.LatentDim)
	w := &writer{
		m:      m,
		frame:  make([]float32, size),
		noise:  make([]float32, size),
		change: make([]float32, size),
		answer: make([]float32, 1), from: make([]float32, 1), to: make([]float32, 1),
		speechIn: make([]ort.Value, len(m.speech.Inputs)), speechOut: make([]ort.Value, len(m.speech.Outputs)),
		flowIn: make([]ort.Value, len(m.flow.Inputs)), flowOut: make([]ort.Value, 1),
	}
	for i := range w.frame { // stands for the start
		w.frame[i] = float32(math.NaN())
	}
	thought := w.tensor(make([]float32, width), 1, width)
	w.speechIn[m.speech.Input("sequence")] = w.tensor(w.frame, 1, 1, size)
	w.speechIn[m.speech.Input("text_embeddings")] = w.tensor([]float32{}, 1, 0, int64(m.Width))
	w.speechOut[conditioning] = thought
	w.speechOut[m.speech.Output("eos_logit")] = w.tensor(w.answer, 1, 1)
	w.flowIn[m.flow.Input("c")] = thought
	w.flowIn[m.flow.Input("x")] = w.tensor(w.noise, 1, size)
	w.flowOut[0] = w.tensor(w.change, 1, size)
	if m.FlowType == flowSteps {
		w.flowIn[m.flow.Input("s")] = w.tensor(w.from, 1, 1)
		w.flowIn[m.flow.Input("t")] = w.tensor(w.to, 1, 1)
	}
	if w.err != nil {
		w.free()
		return nil, w.err
	}
	return w, nil
}

func (w *writer) tensor(data []float32, shape ...int64) ort.Value {
	v, err := ort.Tensor(data, shape...)
	w.err = errors.Join(w.err, err)
	w.owned = append(w.owned, v)
	return v
}

func (w *writer) free() { ort.Free(w.owned...) }

// think has the network take in the last frame and prepare the next one.
func (w *writer) think(ctx context.Context) error {
	return w.m.spoken.Step(ctx, w.speechIn, w.speechOut, w.m.spoken.Len()+1)
}

// makeFrame turns the noise into the next frame.
func (w *writer) makeFrame(ctx context.Context, steps int) error {
	if w.m.FlowType == flowDirect {
		if err := w.m.flow.Run(ctx, w.flowIn, w.flowOut); err != nil {
			return err
		}
		copy(w.frame, w.change)
		return nil
	}
	n := float32(steps)
	for k := range steps {
		w.from[0], w.to[0] = float32(k)/n, float32(k+1)/n
		if err := w.m.flow.Run(ctx, w.flowIn, w.flowOut); err != nil {
			return err
		}
		for i, d := range w.change {
			w.noise[i] += d / n
		}
	}
	copy(w.frame, w.noise)
	return nil
}

const (
	// The sound decoder gets a few frames first, so that people hear something
	// soon, and then more at once, which is quicker.
	firstBatch = 2
	batch      = 12
)

// player turns frames into samples, a few at a time.
type player struct {
	m       *model
	emit    func(pcm []float32) error
	frames  []float32
	started bool
}

func (m *model) newPlayer(emit func([]float32) error) (*player, error) {
	return &player{m: m, emit: emit}, m.playing.CopyFrom(m.fresh)
}

func (p *player) add(ctx context.Context, frame []float32) error {
	p.frames = append(p.frames, frame...)
	enough := firstBatch
	if p.started {
		enough = batch
	}
	if len(p.frames) < enough*p.m.LatentDim {
		return nil
	}
	return p.flush(ctx)
}

func (p *player) flush(ctx context.Context) error {
	n := len(p.frames) / p.m.LatentDim
	if n == 0 {
		return nil
	}
	latent, err := ort.Tensor(p.frames, 1, int64(n), int64(p.m.LatentDim))
	if err != nil {
		return err
	}
	defer ort.Free(latent)
	pcm := make([]float32, n*p.m.SamplesPerFrame)
	audio, err := ort.Tensor(pcm, 1, 1, int64(len(pcm)))
	if err != nil {
		return err
	}
	defer ort.Free(audio)
	sound := p.m.sound
	in, out := make([]ort.Value, len(sound.Inputs)), make([]ort.Value, len(sound.Outputs))
	in[sound.Input("latent")], out[sound.Output("audio")] = latent, audio
	if err := p.m.playing.Step(ctx, in, out, 0); err != nil {
		return err
	}
	p.frames, p.started = p.frames[:0], true
	return p.emit(pcm)
}
