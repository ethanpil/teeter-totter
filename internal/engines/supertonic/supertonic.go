// Package supertonic runs Supertonic 3 (huggingface.co/Supertone/supertonic-3).
// It reads plain text in 31 languages, without phonemes. A voice is a small file
// of style numbers, so any number of voices can be mixed.
package supertonic

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/styletts"
)

func init() {
	core.RegisterEngine("supertonic", core.EngineType{New: open, Unsupported: unsupported})
}

// unsure is what the model takes for a text in any language or in several.
const unsure = "na"

// Around the sound of a part there is about half a second of true silence. Where
// two parts of a section meet, only this much is left of it on each side.
const (
	silence = 0.002
	joint   = sampleRate / 10
)

type engine struct {
	spec    *core.ModelSpec
	model   *model
	indexer indexer
	voices  enginekit.Voices
}

func open(ctx context.Context, o core.LoadOptions) (core.Engine, error) {
	characters, err := readIndexer(o)
	if err != nil {
		return nil, fmt.Errorf("loading Supertonic: %w", err)
	}
	m, err := openModel(ctx, o)
	if err != nil {
		return nil, fmt.Errorf("loading Supertonic: %w", err)
	}
	return &engine{
		spec: o.Spec, model: m, indexer: characters,
		voices: enginekit.Voices{Options: o, Extension: ".json", Parse: parseVoice},
	}, nil
}

func readIndexer(o core.LoadOptions) (indexer, error) {
	file, err := enginekit.OnlyFile(o, "unicode_indexer.json")
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var x indexer
	if err := json.Unmarshal(b, &x); err != nil {
		return nil, fmt.Errorf("unicode_indexer.json: %w", err)
	}
	if len(x) != 1<<16 {
		return nil, fmt.Errorf("unicode_indexer.json: want 65536 numbers, got %d", len(x))
	}
	return x, nil
}

func (e *engine) SampleRate(string) int { return sampleRate }

func (e *engine) Close() error { return e.model.close() }

func (e *engine) Speak(ctx context.Context, in core.Input, emit func([]float32) error) (core.Trace, error) {
	language := e.spec.Language(in.Language)
	if language == nil {
		return core.Trace{}, core.Userf(nil, "%s does not speak the language %q. Choose another language or model.", e.spec.Name, in.Language)
	}
	r, err := e.request(in)
	if err != nil {
		return core.Trace{}, err
	}
	texts, trace := e.read(in, cmp.Or(language.Native, language.Code))
	for i, text := range texts {
		r.ids = e.indexer.ids(text)
		pcm, err := e.model.speak(ctx, r.part(i))
		if err != nil {
			return trace, err
		}
		if note := complaint(pcm); note != "" && !slices.Contains(trace.Notes, note) {
			trace.Notes = append(trace.Notes, note)
		}
		if len(texts) > 1 && !in.KeepSilence {
			pcm = styletts.Trim(pcm, silence, joint)
		}
		clip(pcm)
		if err := emit(pcm); err != nil {
			return trace, err
		}
	}
	return trace, nil
}

// request turns the settings into what the model takes, without the text.
func (e *engine) request(in core.Input) (request, error) {
	v, err := e.voices.Of(in)
	if err != nil {
		return request{}, err
	}
	r := request{
		voice: v,
		steps: int(math.Round(in.Setting("steps", 8))),
		speed: in.Setting("speed", 1.05),
		seed:  uint64(in.Seed),
	}
	if r.steps < 1 || !(r.speed > 0) {
		return request{}, fmt.Errorf("supertonic: %d steps at speed %v are not possible", r.steps, r.speed)
	}
	return r, nil
}

// read returns the texts to say one after another, as the model takes them.
func (e *engine) read(in core.Input, language string) ([]string, core.Trace) {
	tidy := in.Setting("prepare", 1) != 0
	texts := []string{in.Text()}
	if tidy {
		texts = parts(in.Spans, language)
	}
	var out []string
	var trace core.Trace
	var left []rune
	for _, text := range texts {
		if text = letters(text); tidy {
			text = prepare(text, language)
		}
		known, unknown := e.indexer.split(text)
		left = append(left, unknown...)
		if speakable(known) {
			out = append(out, marked(known, language))
			trace.Tokens += utf8.RuneCountInString(out[len(out)-1])
		}
	}
	trace.Sent = strings.Join(out, "\n")
	if len(left) > 0 {
		slices.Sort(left)
		trace.Notes = append(trace.Notes, "Left out, because this model does not know these characters: "+string(slices.Compact(left)))
	}
	if len(out) == 0 {
		trace.Notes = append(trace.Notes, "There is nothing to say in this part.")
	}
	return out, trace
}
