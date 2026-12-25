package supertonic

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/ort"
)

const (
	sampleRate = 44100
	// The model draws the sound in frames of 144 numbers, which the vocoder turns
	// into 3072 samples each.
	frameSize    = 144
	frameSamples = 3072
	textSize     = 256 // numbers that the text encoder gives per character

	// longestPart is far above the 30 seconds that the model ever asks for.
	longestPart = 300 // seconds
)

// model is the four ONNX files, which run one after another.
type model struct {
	duration, encoder, estimator, vocoder *ort.Session
}

func openModel(ctx context.Context, o core.LoadOptions) (_ *model, err error) {
	if err := ort.Init(""); err != nil {
		return nil, err
	}
	m := &model{}
	defer func() {
		if err != nil {
			err = errors.Join(err, m.close())
		}
	}()
	for _, part := range []struct {
		session **ort.Session
		file    string
		inputs  []string
		output  string
	}{
		{&m.duration, "duration_predictor.onnx", []string{"text_ids", "style_dp", "text_mask"}, "duration"},
		{&m.encoder, "text_encoder.onnx", []string{"text_ids", "style_ttl", "text_mask"}, "text_emb"},
		{&m.estimator, "vector_estimator.onnx", []string{"noisy_latent", "text_emb", "style_ttl", "latent_mask", "text_mask", "current_step", "total_step"}, "denoised_latent"},
		{&m.vocoder, "vocoder.onnx", []string{"latent"}, "wav_tts"},
	} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		file, err := findFile(o, part.file)
		if err != nil {
			return nil, err
		}
		*part.session, err = ort.Open(file, ort.Options{Threads: o.Threads, Inputs: part.inputs, Outputs: []string{part.output}})
		if err != nil {
			return nil, err
		}
	}
	return m, nil
}

// findFile returns where the file with this name is that the choice needs. The
// versions of the model keep their files in different folders.
func findFile(o core.LoadOptions, name string) (string, error) {
	needed := o.Spec.Needed(o.Choice)
	i := slices.IndexFunc(needed, func(f core.File) bool { return path.Base(f.Path) == name })
	if i < 0 {
		return "", fmt.Errorf("%s: no file %s for %+v", o.Spec.ID, name, o.Choice)
	}
	return o.File(needed[i].Path)
}

func (m *model) close() error {
	var err error
	for _, s := range []*ort.Session{m.duration, m.encoder, m.estimator, m.vocoder} {
		if s != nil {
			err = errors.Join(err, s.Close())
		}
	}
	return err
}

// request is one text for the model.
type request struct {
	ids   []int64
	voice voice
	steps int
	speed float64
	seed  uint64
}

// part is the request for a further part of the same section, with its own noise.
func (r request) part(i int) request {
	r.seed += uint64(i) << 32
	return r
}

// speak returns the sound of a request. The model decides first how long it will
// be. Then it starts with noise of that length and makes speech of it, step by
// step.
func (m *model) speak(ctx context.Context, r request) ([]float32, error) {
	var t tensors
	defer t.free()
	length := int64(len(r.ids))
	ids := add(&t, r.ids, 1, length)
	textMask := add(&t, ones(len(r.ids)), 1, 1, length)
	sound := add(&t, soundOf(r.voice), 1, soundRows, soundColumns)

	seconds, err := t.run(ctx, m.duration, ids, add(&t, paceOf(r.voice), 1, paceRows, paceColumns), textMask)
	if err != nil {
		return nil, err
	}
	samples, err := lengthOf(seconds, r.speed)
	if err != nil {
		return nil, err
	}
	encoded, err := t.run(ctx, m.encoder, ids, sound, textMask)
	if err != nil {
		return nil, err
	}
	frames := (samples + frameSamples - 1) / frameSamples
	x, err := m.denoise(ctx, &t, r, frames, []ort.Value{
		add(&t, encoded, 1, textSize, length), sound, add(&t, ones(frames), 1, 1, int64(frames)), textMask,
	})
	if err != nil {
		return nil, err
	}
	pcm, err := t.run(ctx, m.vocoder, x)
	if err != nil {
		return nil, err
	}
	if l := level(pcm); math.IsNaN(l) || math.IsInf(l, 0) {
		return nil, errors.New("the model returned a damaged sound")
	}
	return pcm[:min(samples, len(pcm))], nil
}

// denoise turns noise into frames of sound. The inputs that stay the same come
// from the caller, in the order of the model.
func (m *model) denoise(ctx context.Context, t *tensors, r request, frames int, same []ort.Value) (ort.Value, error) {
	size := frameSize * frames
	x := add(t, noise(r.seed, size), 1, frameSize, int64(frames))
	next := add(t, make([]float32, size), 1, frameSize, int64(frames))
	step := []float32{0} // shared with its tensor
	in := append(append([]ort.Value{x}, same...), add(t, step, 1), add(t, []float32{float32(r.steps)}, 1))
	out := []ort.Value{next}
	if t.err != nil {
		return nil, t.err
	}
	for i := range r.steps {
		step[0] = float32(i)
		if err := m.estimator.Run(ctx, in, out); err != nil {
			return nil, err
		}
		in[0], out[0] = out[0], in[0]
	}
	return in[0], nil
}

// lengthOf turns the answer of the duration predictor into samples.
func lengthOf(seconds []float32, speed float64) (int, error) {
	if len(seconds) != 1 {
		return 0, fmt.Errorf("the model gave %d lengths instead of one", len(seconds))
	}
	d := float64(seconds[0]) / speed
	if !(d > 0 && d < longestPart) {
		return 0, fmt.Errorf("the model wants to speak for %v seconds", d)
	}
	return max(1, int(d*sampleRate)), nil
}

func ones(n int) []float32 { return slices.Repeat([]float32{1}, n) }

// tensors holds the inputs of a request, to free them together. After a failure
// it makes no more of them, and run reports it.
type tensors struct {
	all []ort.Value
	err error
}

func add[T ort.Element](t *tensors, data []T, shape ...int64) ort.Value {
	if t.err != nil {
		return nil
	}
	v, err := ort.Tensor(data, shape...)
	if err != nil {
		t.err = err
		return nil
	}
	t.all = append(t.all, v)
	return v
}

func (t *tensors) free() { ort.Free(t.all...) }

// run returns a copy of the only output of a model.
func (t *tensors) run(ctx context.Context, s *ort.Session, in ...ort.Value) ([]float32, error) {
	if t.err != nil {
		return nil, t.err
	}
	out := []ort.Value{nil}
	if err := s.Run(ctx, in, out); err != nil {
		return nil, err
	}
	defer ort.Free(out...)
	data, err := ort.Floats(out[0])
	if err != nil {
		return nil, err
	}
	return slices.Clone(data), nil
}
