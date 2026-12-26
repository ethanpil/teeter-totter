// Package piper runs the voices of Piper (github.com/OHF-Voice/piper1-gpl).
//
// Every voice is a model of its own. It takes phonemes, which mostly come from
// espeak-ng, and makes the sound of a whole sentence in one run. The steps follow
// piper1-gpl 1.9.2, because the voices were trained on what it makes of a text.
// The differences are:
//
//   - Marks such as 。 and । reach voices that were trained with full stops.
//   - Text for voices that were trained on letters is written in small letters,
//     and divided into sentences.
//   - Typed IPA is tidied, and a mark after it is kept.
package piper

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/engines/piper/hebrew"
)

func init() {
	core.RegisterEngine("piper", core.EngineType{
		New:         open,
		Unsupported: unsupported,
		PerVoice:    true,
	})
}

func unsupported(spec *core.ModelSpec, c core.Choice, text string) []rune {
	if base, _, _ := strings.Cut(c.Language, "-"); base == "he" {
		return hebrew.Unsupported(text)
	}
	if v := spec.Voice(c.Voice); v != nil {
		if letters, _ := v.Options["letters"].(string); letters != "" {
			return notIn(letters, text)
		}
	}
	return enginekit.UnknownToEspeak(c.Language, text)
}

type engine struct {
	options core.LoadOptions
	voice   *voice // nil after a voice could not be opened
}

func open(ctx context.Context, o core.LoadOptions) (core.Engine, error) {
	e := &engine{options: o}
	if err := e.use(ctx, o.Choice.Voice); err != nil {
		return nil, err
	}
	return e, nil
}

// use makes id the loaded voice.
func (e *engine) use(ctx context.Context, id string) error {
	if e.voice != nil && e.voice.id == id {
		return nil
	}
	if err := e.Close(); err != nil { // first, so that there are never two in memory
		return err
	}
	v, err := openVoice(ctx, e.options, id)
	if err != nil {
		return fmt.Errorf("loading the Piper voice %s: %w", id, err)
	}
	e.voice = v
	return nil
}

func (e *engine) Close() error {
	if e.voice == nil {
		return nil
	}
	v := e.voice
	e.voice = nil
	return v.Close()
}

func (e *engine) SampleRate(id string) int {
	if e.voice != nil && e.voice.id == id {
		return e.voice.config.Audio.SampleRate
	}
	if v := e.options.Spec.Voice(id); v != nil && v.SampleRate > 0 {
		return v.SampleRate
	}
	return e.options.Spec.SampleRate
}

func (e *engine) Speak(ctx context.Context, in core.Input, emit func([]float32) error) (core.Trace, error) {
	if err := e.use(ctx, in.Voice); err != nil {
		return core.Trace{}, err
	}
	v := e.voice
	s, err := v.style(in)
	if err != nil {
		return core.Trace{}, err
	}
	text, err := readSpans(ctx, v.frontend, v.spans(in.Spans))
	if err != nil {
		return core.Trace{}, err
	}
	sentences, trace := v.encode(text)
	pause := make([]float32, int(max(0, in.Setting("sentence_silence", 0))*float64(v.config.Audio.SampleRate)))
	for i, ids := range sentences {
		if i > 0 && len(pause) > 0 {
			clear(pause) // the receiver may have changed it
			if err := emit(pause); err != nil {
				return trace, err
			}
		}
		if err := v.say(ctx, ids, s, emit); err != nil {
			return trace, err
		}
	}
	return trace, nil
}

// encode returns the numbers of each sentence that has something to say.
func (v *voice) encode(r reading) ([][]int64, core.Trace) {
	trace := core.Trace{Sent: r.text, Notes: slices.Clone(v.notes)}
	var sentences [][]int64
	var phonemes, unknown []string
	for _, s := range r.sentences {
		if !hasLetter(s.Phonemes) { // noise that would be brought to full volume
			continue
		}
		known := v.config.marks(s.Phonemes)
		ids, missing := v.config.ids(known)
		sentences = append(sentences, ids)
		phonemes = append(phonemes, known)
		unknown = append(unknown, missing...)
		trace.Tokens += len(ids)
	}
	trace.Phonemes = strings.Join(phonemes, "\n")
	if len(sentences) == 0 {
		trace.Notes = append(trace.Notes, "There is nothing to say in this part.")
	}
	if len(r.skipped) > 0 {
		trace.Notes = append(trace.Notes, "Left out, because this voice cannot read it: "+strings.Join(r.skipped, " "))
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		trace.Notes = append(trace.Notes, "Left out, because this voice does not know these sounds: "+strings.Join(slices.Compact(unknown), " "))
	}
	return sentences, trace
}
