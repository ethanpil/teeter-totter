// Package styletts runs small models of the StyleTTS 2 family that were exported
// with the same inputs and outputs: Kokoro 82M and Kitten TTS 2. They read
// phonemes and say a whole part in one run. A voice is a table with one row of
// style numbers for every length of the text.
package styletts

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/misaki"
	"github.com/ethanpil/teeter-totter/internal/ort"
)

// Recipe is what differs between the models.
type Recipe struct {
	Alphabet *misaki.Alphabet
	// Frame adds the numbers that mark the start and end of a text.
	Frame func(ids []int64) []int64
	// Row picks the row of a voice for a framed text.
	Row func(framed int) int
	// Longest is how many symbols the model takes at once.
	Longest int
	// Cut removes the silence at both ends of a part.
	Cut func(Sound) []float32
	// KeepMemory lets the model hold on to its memory between parts.
	KeepMemory bool
	// Voice returns the voice, or the mix of voices, of a request.
	Voice func(in core.Input) (Voice, error)
}

// Engine implements core.Engine. Its controls are "speed" and "part_length".
type Engine struct {
	recipe      Recipe
	spec        *core.ModelSpec
	model       *model
	phonemizers map[string]*misaki.Phonemizer // by language code
}

// Open loads the only ONNX file that the choice needs.
func Open(ctx context.Context, o core.LoadOptions, r Recipe) (*Engine, error) {
	file, err := OnlyFile(o, ".onnx")
	if err != nil {
		return nil, err
	}
	if err := enginekit.StartEspeak(o.DataDir); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m, err := openModel(file, o.Threads, r.KeepMemory)
	if err != nil {
		return nil, err
	}
	return &Engine{recipe: r, spec: o.Spec, model: m, phonemizers: map[string]*misaki.Phonemizer{}}, nil
}

// OnlyFile returns where the one file with an extension is that a choice needs.
func OnlyFile(o core.LoadOptions, extension string) (string, error) {
	var found []string
	for _, f := range o.Spec.Needed(o.Choice) {
		if path.Ext(f.Path) == extension {
			found = append(found, f.Path)
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("%s: want one %s file for %+v, got %q", o.Spec.ID, extension, o.Choice, found)
	}
	return o.File(found[0])
}

// Unsupported is core.EngineType.Unsupported for these models.
func Unsupported(spec *core.ModelSpec, language, text string) []rune {
	return misaki.Unsupported(nativeLanguage(spec, language), text)
}

// nativeLanguage returns the name of a language for misaki.
func nativeLanguage(spec *core.ModelSpec, code string) string {
	if l := spec.Language(code); l != nil && l.Native != "" {
		return l.Native
	}
	return strings.ToLower(code)
}

func (e *Engine) SampleRate(string) int { return e.spec.SampleRate }

func (e *Engine) Close() error { return e.model.close() }

func (e *Engine) Speak(ctx context.Context, in core.Input, emit func([]float32) error) (core.Trace, error) {
	voice, err := e.recipe.Voice(in)
	if err != nil {
		return core.Trace{}, err
	}
	phonemizer, err := e.phonemizer(in.Language)
	if err != nil {
		return core.Trace{}, err
	}
	sounds, err := phonemizer.Phonemes(in.Spans)
	if err != nil {
		return core.Trace{}, err
	}
	trace := core.Trace{Sent: written(in.Spans), Notes: notes(sounds)}
	if !strings.ContainsFunc(sounds.Phonemes, unicode.IsLetter) {
		trace.Notes = append(trace.Notes, "There is nothing to say in this part.")
		return trace, nil
	}
	length := min(max(1, int(in.Setting("part_length", float64(e.recipe.Longest)))), e.recipe.Longest)
	parts := misaki.Split(sounds.Phonemes, length)
	trace.Phonemes = strings.Join(parts, "\n")
	pause := int(e.spec.Chunk.Gap * float64(e.spec.SampleRate))
	for i, part := range parts {
		if i > 0 && pause > 0 {
			if err := emit(make([]float32, pause)); err != nil {
				return trace, err
			}
		}
		ids := e.recipe.Frame(e.recipe.Alphabet.IDs(part))
		trace.Tokens += len(ids)
		if err := e.say(ctx, ids, voice, in, emit); err != nil {
			return trace, err
		}
	}
	return trace, nil
}

func (e *Engine) say(ctx context.Context, ids []int64, voice Voice, in core.Input, emit func([]float32) error) error {
	speed := in.Setting("speed", 1)
	if !(speed > 0) {
		return fmt.Errorf("%s: speed %v must be above 0", e.spec.ID, speed)
	}
	sound, err := e.model.run(ctx, ids, voice.row(e.recipe.Row(len(ids))), float32(speed))
	if err != nil {
		return err
	}
	pcm := sound.PCM
	if !in.KeepSilence {
		pcm = e.recipe.Cut(sound)
		fade(pcm)
	}
	clip(pcm)
	if len(pcm) == 0 {
		return nil
	}
	return emit(pcm)
}

func (e *Engine) phonemizer(language string) (*misaki.Phonemizer, error) {
	if p := e.phonemizers[language]; p != nil {
		return p, nil
	}
	if e.spec.Language(language) == nil {
		return nil, core.Userf(nil, "%s does not speak the language %q. Choose another language or model.", e.spec.Name, language)
	}
	p, err := misaki.New(nativeLanguage(e.spec, language), e.recipe.Alphabet)
	if err != nil {
		return nil, err
	}
	e.phonemizers[language] = p
	return p, nil
}

// written shows the spans as a person would type them.
func written(spans []core.Span) string {
	var b strings.Builder
	for _, s := range spans {
		if s.IPA != "" {
			fmt.Fprintf(&b, "[%s](/%s/)", s.Word, s.IPA)
		} else {
			b.WriteString(s.Text)
		}
	}
	return b.String()
}

func notes(r misaki.Result) []string {
	var out []string
	if len(r.Guessed) > 0 {
		out = append(out, "Not in the dictionary, so said by spelling rules: "+strings.Join(r.Guessed, ", "))
	}
	if r.Dropped != "" {
		out = append(out, "Left out, because this model does not know these sounds: "+r.Dropped)
	}
	return out
}

// UnknownVoice is the error for a voice that a model does not have.
func UnknownVoice(spec *core.ModelSpec, id string) error {
	return core.Userf(nil, "%s has no voice called %q. Choose another voice.", spec.Name, id)
}

// Sound is what a model returns for one part.
type Sound struct {
	PCM []float32
	// Durations holds the length of every number of the text, in frames. Only
	// Kitten returns it.
	Durations []int64
}

type model struct{ session *ort.Session }

func openModel(file string, threads int, keepMemory bool) (*model, error) {
	if err := ort.Init(""); err != nil {
		return nil, err
	}
	s, err := ort.Open(file, ort.Options{
		Threads: threads, KeepMemory: keepMemory, Inputs: []string{"input_ids", "style", "speed"},
	})
	if err != nil {
		return nil, err
	}
	if s.Output("waveform") < 0 {
		return nil, errors.Join(fmt.Errorf("%s has no output named waveform", filepath.Base(file)), s.Close())
	}
	return &model{s}, nil
}

func (m *model) close() error { return m.session.Close() }

func (m *model) run(ctx context.Context, ids []int64, style []float32, speed float32) (Sound, error) {
	var in [3]ort.Value
	defer func() { ort.Free(in[:]...) }()
	var err error
	if in[0], err = ort.Tensor(ids, 1, int64(len(ids))); err != nil {
		return Sound{}, err
	}
	if in[1], err = ort.Tensor(style, 1, int64(len(style))); err != nil {
		return Sound{}, err
	}
	if in[2], err = ort.Tensor([]float32{speed}, 1); err != nil {
		return Sound{}, err
	}
	out := make([]ort.Value, len(m.session.Outputs))
	defer func() { ort.Free(out...) }()
	if err := m.session.Run(ctx, in[:], out); err != nil {
		return Sound{}, err
	}
	return m.sound(out)
}

// sound copies the results, whose memory goes away with the tensors.
func (m *model) sound(out []ort.Value) (Sound, error) {
	pcm, err := ort.Floats(out[m.session.Output("waveform")])
	if err != nil {
		return Sound{}, err
	}
	s := Sound{PCM: slices.Clone(pcm)}
	if i := m.session.Output("durations"); i >= 0 {
		durations, err := ort.Data[int64](out[i])
		if err != nil {
			return Sound{}, err
		}
		s.Durations = slices.Clone(durations)
	}
	return s, nil
}
