package phonon

import (
	"context"
	"math"

	"github.com/ethanpil/teeter-totter/internal/ort"
)

// part is a stretch of text to speak in one go.
type part struct {
	voice  *ort.State // after listening to the voice; only read
	ids    []int64
	limits limits
	noise  func([]float32) // fills in random numbers
	pace   float32
}

// limits decides when a part ends.
type limits struct {
	threshold float64 // the network has finished when its answer is above this
	tail      int     // frames to go on after it
	longest   int     // frames to stop at in any case
}

// speak makes the sound of a part frame by frame. ended tells whether the
// network found the end by itself.
func (m *model) speak(ctx context.Context, p part, emit func(pcm []float32) error) (ended bool, err error) {
	if err := m.spoken.CopyFrom(p.voice); err != nil {
		return false, err
	}
	if err := m.listen(ctx, m.spoken, request{ids: p.ids}); err != nil {
		return false, err
	}
	sound, err := m.newPlayer(emit)
	if err != nil {
		return false, err
	}
	w, err := m.newWriter(p.pace)
	if err != nil {
		return false, err
	}
	defer w.free()
	last := p.limits.longest - 1
	for i := 0; i <= last; i++ {
		p.noise(w.noise)
		if err := w.write(ctx); err != nil {
			return false, err
		}
		if err := sound.add(ctx, w.frame); err != nil {
			return false, err
		}
		if !ended && float64(w.answer[0]) > p.limits.threshold {
			ended, last = true, i+p.limits.tail
		}
	}
	return ended, sound.flush(ctx)
}

// writer makes one frame after another. Its tensors lie over the slices below and
// are used again and again.
type writer struct {
	m      *model
	frame  []float32 // the last one made, which the network continues
	noise  []float32 // becomes the next one
	made   []float32 // the next one
	answer []float32 // how sure the network is that it has finished

	in, out []ort.Value
}

func (m *model) newWriter(pace float32) (*writer, error) {
	w := &writer{
		m:      m,
		frame:  make([]float32, frameSize),
		noise:  make([]float32, frameSize),
		made:   make([]float32, frameSize),
		answer: make([]float32, 1),
		out:    make([]ort.Value, len(m.speech.Outputs)),
	}
	for i := range w.frame { // stands for the start
		w.frame[i] = float32(math.NaN())
	}
	var err error
	if w.in, err = m.tensors(request{frame: w.frame, noise: w.noise, pace: pace}); err != nil {
		return nil, err
	}
	if w.out[m.speech.Output("latent_out")], err = ort.Tensor(w.made, 1, 1, frameSize); err == nil {
		w.out[m.speech.Output("eos_logit")], err = ort.Tensor(w.answer, 1, 1)
	}
	if err != nil {
		w.free()
		return nil, err
	}
	return w, nil
}

func (w *writer) free() {
	ort.Free(w.in...)
	ort.Free(w.out...)
}

func (w *writer) write(ctx context.Context) error {
	if err := w.m.spoken.Step(ctx, w.in, w.out, w.m.spoken.Len()+1); err != nil {
		return err
	}
	copy(w.frame, w.made)
	return nil
}

const (
	// The sound network gets a few frames first, so that people hear something
	// soon, and then twice as many each time, which is quicker. Many frames at
	// once would need gigabytes of memory.
	firstBatch = 2
	fullBatch  = 8
)

// player turns frames into samples, a few at a time.
type player struct {
	m      *model
	emit   func(pcm []float32) error
	frames []float32
	batch  int
}

func (m *model) newPlayer(emit func([]float32) error) (*player, error) {
	return &player{m: m, emit: emit, batch: firstBatch}, m.playing.Reset()
}

func (p *player) add(ctx context.Context, frame []float32) error {
	p.frames = append(p.frames, frame...)
	if len(p.frames) < p.batch*frameSize {
		return nil
	}
	p.batch = min(2*p.batch, fullBatch)
	return p.flush(ctx)
}

func (p *player) flush(ctx context.Context) error {
	n := len(p.frames) / frameSize
	if n == 0 {
		return nil
	}
	latent, err := ort.Tensor(p.frames, 1, int64(n), frameSize)
	if err != nil {
		return err
	}
	defer ort.Free(latent)
	pcm := make([]float32, n*frameSamples)
	audio, err := ort.Tensor(pcm, 1, 1, int64(len(pcm)))
	if err != nil {
		return err
	}
	defer ort.Free(audio)
	sound, past := p.m.sound, p.m.playing
	in, out := make([]ort.Value, len(sound.Inputs)), make([]ort.Value, len(sound.Outputs))
	in[sound.Input("latent")], out[sound.Output("audio")] = latent, audio
	if err := past.Step(ctx, in, out, min(past.Len()+n*soundSteps, soundMemory)); err != nil {
		return err
	}
	p.frames = p.frames[:0]
	return p.emit(pcm)
}
