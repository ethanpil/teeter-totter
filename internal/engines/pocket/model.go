package pocket

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/ort"
)

// How a bundle turns noise into the next frame of sound.
const (
	flowSteps  = "lsd"      // in one or more steps, each of which adds something
	flowDirect = "drifting" // in one go
)

const (
	pastAxis = 2 // of the tensors that remember the voice, the text and the speech so far
	noAxis   = -1

	// usualLength is enough for ten seconds of a voice, fifty tokens, and their
	// speech. Longer ones only need more memory.
	usualLength = 420
)

// model holds the networks of one bundle. A bundle speaks one language.
type model struct {
	*bundle
	tokenizer *tokenizer
	marker    []float32 // stands before every voice

	text   *ort.Session // tokens to numbers
	speech *ort.Session // writes one frame after another
	flow   *ort.Session // makes a frame out of noise
	sound  *ort.Session // frames to samples

	spoken  *ort.State // of speech: voice, text and frames so far
	playing *ort.State // of sound
	fresh   *ort.State // of sound, before the first frame
}

// findFile returns the file whose name starts with stem, among those that the
// choice needs.
func findFile(o core.LoadOptions, stem string) (string, error) {
	for _, f := range o.Spec.Needed(o.Choice) {
		if strings.HasPrefix(path.Base(f.Path), stem) {
			return o.File(f.Path)
		}
	}
	return "", fmt.Errorf("the description of %s has no %s for %s", o.Spec.ID, stem, o.Choice.Language)
}

func openModel(ctx context.Context, o core.LoadOptions) (m *model, err error) {
	m = &model{}
	defer func() {
		if err != nil {
			err = errors.Join(err, m.close())
		}
	}()
	if err := ort.Init(""); err != nil {
		return m, err
	}
	if err := m.read(o); err != nil {
		return m, err
	}
	for _, s := range []struct {
		stem    string
		threads int
		to      **ort.Session
	}{
		{"text_conditioner", 1, &m.text},
		{"flow_lm_main", o.Threads, &m.speech},
		{"flow_lm_flow", 1, &m.flow},
		{"mimi_decoder", o.Threads, &m.sound},
	} {
		if err := ctx.Err(); err != nil {
			return m, err
		}
		file, err := findFile(o, s.stem)
		if err != nil {
			return m, err
		}
		if *s.to, err = ort.Open(file, ort.Options{Threads: s.threads}); err != nil {
			return m, err
		}
	}
	if err := m.check(); err != nil {
		return m, err
	}
	return m, m.prepareStates()
}

// check makes sure that the networks have the inputs and outputs used here.
func (m *model) check() error {
	flow := []string{"c", "x"}
	if m.FlowType == flowSteps {
		flow = append(flow, "s", "t")
	}
	for _, s := range []struct {
		name            string
		session         *ort.Session
		inputs, outputs []string
	}{
		{"text", m.text, []string{"token_ids"}, []string{"embeddings"}},
		{"speech", m.speech, []string{"sequence", "text_embeddings"}, []string{"conditioning", "eos_logit"}},
		{"flow", m.flow, flow, nil}, // its only output has different names
		{"sound", m.sound, []string{"latent"}, []string{"audio"}},
	} {
		for _, name := range s.inputs {
			if s.session.Input(name) < 0 {
				return fmt.Errorf("the %s network has no input %q", s.name, name)
			}
		}
		for _, name := range s.outputs {
			if s.session.Output(name) < 0 {
				return fmt.Errorf("the %s network has no output %q", s.name, name)
			}
		}
	}
	dims := m.speech.Outputs[m.speech.Output("conditioning")].Dims
	if len(dims) != 2 || dims[1] < 1 || len(m.flow.Inputs) != len(flow) || len(m.flow.Outputs) != 1 {
		return errors.New("the speech and flow networks are of an unknown kind")
	}
	return nil
}

// read loads the small files.
func (m *model) read(o core.LoadOptions) error {
	file, err := findFile(o, "bundle.json")
	if err != nil {
		return err
	}
	if m.bundle, err = readBundle(file); err != nil {
		return err
	}
	if file, err = findFile(o, "tokenizer.model"); err != nil {
		return err
	}
	if m.tokenizer, err = readTokenizer(file); err != nil {
		return err
	}
	if file, err = findFile(o, "bos_before_voice.npy"); err != nil {
		return err
	}
	if m.marker, err = readVector(file, m.Width); err != nil {
		return fmt.Errorf("bos_before_voice.npy: %w", err)
	}
	return nil
}

func (m *model) prepareStates() (err error) {
	if m.fresh, err = newState(m.sound, m.SoundState, noAxis, 0); err != nil {
		return err
	}
	if m.playing, err = newState(m.sound, m.SoundState, noAxis, 0); err != nil {
		return err
	}
	m.spoken, err = newState(m.speech, m.SpeechState, pastAxis, usualLength)
	return err
}

// newState makes the state of a network before its first run. Some networks have
// switches that say "this is the first run".
func newState(s *ort.Session, list []stateEntry, axis, capacity int) (*ort.State, error) {
	st, err := s.NewState(ort.StateOptions{Next: next(list), Axis: axis, Capacity: capacity})
	if err != nil {
		return nil, err
	}
	for _, e := range list {
		if e.Fill != "ones" {
			continue
		}
		v, err := st.Past(e.Input)
		if err == nil {
			err = switchOn(v)
		}
		if err != nil {
			st.Close()
			return nil, err
		}
	}
	return st, nil
}

func switchOn(v ort.Value) error {
	flags, err := ort.Data[bool](v)
	for i := range flags {
		flags[i] = true
	}
	return err
}

func (m *model) close() error {
	for _, st := range []*ort.State{m.spoken, m.playing, m.fresh} {
		if st != nil {
			st.Close()
		}
	}
	var errs []error
	for _, s := range []*ort.Session{m.text, m.speech, m.flow, m.sound} {
		if s != nil {
			errs = append(errs, s.Close())
		}
	}
	return errors.Join(errs...)
}

// listen runs the speech network over a voice or a text, without speaking yet.
func (m *model) listen(ctx context.Context, st *ort.State, e embedding) error {
	latent, err := ort.Tensor([]float32{}, 1, 0, int64(m.LatentDim))
	if err != nil {
		return err
	}
	defer ort.Free(latent)
	heard, err := ort.Tensor(e.data, 1, int64(e.frames()), int64(e.width))
	if err != nil {
		return err
	}
	defer ort.Free(heard)
	in, out := make([]ort.Value, len(m.speech.Inputs)), make([]ort.Value, len(m.speech.Outputs))
	defer func() { ort.Free(out...) }()
	in[m.speech.Input("sequence")], in[m.speech.Input("text_embeddings")] = latent, heard
	return st.Step(ctx, in, out, st.Len()+e.frames())
}

// hear returns the state after a voice. Every part of a text starts from it.
func (m *model) hear(ctx context.Context, voice embedding) (*ort.State, error) {
	st, err := newState(m.speech, m.SpeechState, pastAxis, 0)
	if err != nil {
		return nil, err
	}
	all := embedding{m.Width, append(append([]float32(nil), m.marker...), voice.data...)}
	if err := m.listen(ctx, st, all); err != nil {
		st.Close()
		return nil, err
	}
	return st, nil
}

// embed turns tokens into what the speech network reads.
func (m *model) embed(ctx context.Context, ids []int64) (embedding, error) {
	tokens, err := ort.Tensor(ids, 1, int64(len(ids)))
	if err != nil {
		return embedding{}, err
	}
	defer ort.Free(tokens)
	r, err := m.text.RunNamed(ctx, map[string]ort.Value{"token_ids": tokens})
	if err != nil {
		return embedding{}, err
	}
	defer r.Free()
	data, err := r.Floats("embeddings")
	if err != nil {
		return embedding{}, err
	}
	if len(data) != len(ids)*m.Width {
		return embedding{}, fmt.Errorf("pocket: %d numbers for %d tokens", len(data), len(ids))
	}
	return embedding{m.Width, append([]float32(nil), data...)}, nil
}
