package phonon

import (
	"context"
	"errors"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/ort"
)

const (
	sampleRate   = 24000
	frameSamples = 1920 // a frame is 80 ms
	frameSize    = 32   // numbers that describe a frame
	voiceWidth   = 512  // numbers for each frame of a voice
	endThreshold = 4.0  // the network has finished when its answer is above this

	pastAxis = 2 // of the tensors that remember the voice, the text and the speech so far

	// usualLength is enough for a voice, fifty tokens and their speech. Longer
	// parts only need more memory.
	usualLength = 420

	// The sound network remembers a few steps per frame, up to a limit.
	soundSteps  = 16
	soundMemory = 250
)

// The files of a version, as in the model description.
const (
	speechFull    = "flow_lm_w16.onnx"
	speechCompact = "flow_lm_int8rr.onnx"
	soundFile     = "mimi_decoder_w16.onnx"
	tokenizerFile = "tokenizer.json"
)

type model struct {
	tokenizer *tokenizer
	speech    *ort.Session // writes one frame after another
	sound     *ort.Session // frames to samples

	spoken  *ort.State // of speech: voice, text and frames so far
	playing *ort.State // of sound
}

func openModel(ctx context.Context, o core.LoadOptions) (m *model, err error) {
	m = &model{}
	defer func() {
		if err != nil {
			err = errors.Join(err, m.close())
		}
	}()
	file, err := o.File(tokenizerFile)
	if err != nil {
		return m, err
	}
	if m.tokenizer, err = readTokenizer(file); err != nil {
		return m, err
	}
	if err := ort.Init(""); err != nil {
		return m, err
	}
	speech := speechFull
	if o.Choice.Variant == "compact" {
		speech = speechCompact
	}
	if m.speech, err = openNetwork(ctx, o, speech,
		[]string{"text_ids", "voice_latents", "latent", "noise", "num_speakers", "duration_delta"}, []string{"latent_out", "eos_logit"}); err != nil {
		return m, err
	}
	if m.sound, err = openNetwork(ctx, o, soundFile, []string{"latent"}, []string{"audio"}); err != nil {
		return m, err
	}
	if m.spoken, err = newState(m.speech, usualLength); err != nil {
		return m, err
	}
	m.playing, err = newState(m.sound, soundMemory)
	return m, err
}

// openNetwork also checks the inputs and outputs, because newer versions of the
// model work in another way.
func openNetwork(ctx context.Context, o core.LoadOptions, name string, inputs, outputs []string) (*ort.Session, error) {
	file, err := o.File(name)
	if err != nil {
		return nil, err
	}
	s, err := ort.Open(ctx, file, ort.Options{Threads: o.Threads})
	if err != nil {
		return nil, err
	}
	if err := s.Require(inputs, outputs); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func newState(s *ort.Session, capacity int) (*ort.State, error) {
	return s.NewState(ort.StateOptions{Next: nextState, Axis: pastAxis, Capacity: capacity})
}

// nextState names the output that becomes a state input of the next run.
func nextState(input string) string {
	if rest, ok := strings.CutPrefix(input, "past_key_values."); ok {
		return "present." + rest
	}
	if rest, ok := strings.CutPrefix(input, "past_"); ok {
		return "present_" + rest
	}
	return ""
}

func (m *model) close() error {
	m.spoken.Close()
	m.playing.Close()
	return errors.Join(m.speech.Close(), m.sound.Close())
}

// request is what the speech network takes in at once: a voice, a text or the
// last frame. The others are empty.
type request struct {
	voice []float32 // voiceWidth rows
	ids   []int64
	frame []float32
	noise []float32 // becomes the next frame
	pace  float32   // below 0 is faster
}

// tensors lays a request out for the network. They share its memory.
func (m *model) tensors(r request) ([]ort.Value, error) {
	in := make([]ort.Value, len(m.speech.Inputs))
	var errs []error
	set := func(name string, v ort.Value, err error) {
		in[m.speech.Input(name)] = v
		errs = append(errs, err)
	}
	floats := func(name string, data []float32, shape ...int64) {
		v, err := ort.Tensor(data, shape...)
		set(name, v, err)
	}
	floats("voice_latents", r.voice, 1, voiceWidth, int64(len(r.voice)/voiceWidth))
	floats("latent", r.frame, 1, int64(len(r.frame)/frameSize), frameSize)
	floats("noise", r.noise, 1, frameSize)
	floats("duration_delta", []float32{r.pace}, 1)
	ids, err := ort.Tensor(r.ids, 1, int64(len(r.ids)))
	set("text_ids", ids, err)
	speakers, err := ort.Tensor([]int64{1}, 1)
	set("num_speakers", speakers, err)
	if err := errors.Join(errs...); err != nil {
		ort.Free(in...)
		return nil, err
	}
	return in, nil
}

// listen has the speech network take in a voice or a text, without speaking yet.
// One run must not have both: the result would be wrong.
func (m *model) listen(ctx context.Context, st *ort.State, r request) error {
	r.noise = make([]float32, frameSize)
	in, err := m.tensors(r)
	if err != nil {
		return err
	}
	defer ort.Free(in...)
	out := make([]ort.Value, len(m.speech.Outputs))
	defer ort.Free(out...)
	return st.Step(ctx, in, out, st.Len()+len(r.voice)/voiceWidth+len(r.ids))
}

// hear returns the state after a voice. Every part of a text starts from it.
func (m *model) hear(ctx context.Context, voice []float32) (*ort.State, error) {
	st, err := newState(m.speech, len(voice)/voiceWidth)
	if err != nil {
		return nil, err
	}
	if err := m.listen(ctx, st, request{voice: voice}); err != nil {
		st.Close()
		return nil, err
	}
	return st, nil
}
