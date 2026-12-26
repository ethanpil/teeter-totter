// Package chatterbox runs Chatterbox Nano by Resemble AI
// (huggingface.co/ResembleAI/chatterbox-nano) in the ONNX version of KitsuMate.
// A language model writes speech as a row of numbers, 25 for a second, and a
// decoder turns the whole row into sound at the end. A voice is what an encoder
// made of a recording, so cloning needs that encoder and nothing else.
//
// The makers' own program marks its sound with an inaudible watermark. It is not
// part of the model, and this package does not add it.
package chatterbox

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
)

func init() {
	core.RegisterEngine("chatterbox", core.EngineType{New: open, Unsupported: unsupported})
}

type engine struct {
	options core.LoadOptions
	model   *model
	cloner  cloner

	voice    *voice // the last one, ready to speak
	voiceKey voiceKey
}

type voiceKey struct {
	preset, clone string
	recording     recording
}

func open(ctx context.Context, o core.LoadOptions) (core.Engine, error) {
	m, err := openModel(ctx, o)
	if err != nil {
		return nil, fmt.Errorf("loading Chatterbox: %w", err)
	}
	return &engine{options: o, model: m, cloner: newCloner(o)}, nil
}

func (e *engine) SampleRate(string) int { return sampleRate }

func (e *engine) Close() error { return e.model.close() }

func (e *engine) Speak(ctx context.Context, in core.Input, emit func([]float32) error) (core.Trace, error) {
	s := settingsOf(in)
	t := e.model.tokenizer.read(in.Text(), s.prepare)
	trace := core.Trace{Sent: t.words, Tokens: len(t.ids)}
	if missing := foreign(t.words); missing != "" {
		trace.Notes = append(trace.Notes, "This model only speaks English, and may misread or skip these letters: "+missing)
	}
	if !t.speakable() {
		trace.Notes = append(trace.Notes, "There is nothing in this part that the model can say.")
		return trace, nil
	}
	began := time.Now()
	note, err := e.useVoice(ctx, in, s.recording)
	trace.PrepareSecs = time.Since(began).Seconds()
	if err != nil {
		return trace, err
	}
	if note != "" {
		trace.Notes = append(trace.Notes, note)
	}
	speech, ended, err := e.model.write(ctx, t.ids, s.limits(t), newSampler(s.sampling, in.Seed))
	if err != nil {
		return trace, err
	}
	if !ended {
		enginekit.CutOff(&trace, float64(len(speech))/tokenRate, t.words)
	}
	if len(speech) == 0 {
		trace.Notes = append(trace.Notes, "The model stopped before it said anything. Regenerate this part.")
		return trace, nil
	}
	pcm, err := e.model.decode(ctx, *e.voice, speech, s.faster)
	if err != nil {
		return trace, err
	}
	return trace, emit(pcm)
}

// settings are the controls in the units of the model.
type settings struct {
	sampling  sampling
	shortest  float64 // times the usual limit; 0 = none
	longest   float64 // times the usual limit
	unstick   bool
	prepare   bool
	faster    bool
	recording recording
}

func settingsOf(in core.Input) settings {
	return settings{
		sampling: sampling{
			temperature: in.Setting("temperature", 0.8),
			topP:        in.Setting("top_p", 0.95),
			topK:        int(math.Round(in.Setting("top_k", 1000))),
			penalty:     in.Setting("repetition_penalty", 1.2),
		},
		shortest:  in.Setting("shortest", 1),
		longest:   in.Setting("length_limit", 1),
		unstick:   in.Setting("unstick", 1) != 0,
		prepare:   in.Setting("prepare", 1) != 0,
		faster:    in.Setting("faster", 0) != 0,
		recording: recording{seconds: in.Setting("clone_seconds", 15), level: in.Setting("clone_level", 1) != 0},
	}
}

// Speech for a letter takes 0.84 to 1.7 numbers. When a sound tag follows a very
// short sentence, the model often stops at the tag; what it had made by then was
// never more than 0.72 for a letter of the whole text. When several tags come
// first, their sounds must not use up what the words need. With 15 for a tag, the
// model sometimes says the sentence twice.
const (
	leastPerLetter = 0.9
	leastPerTag    = 8
	mostPerLetter  = 3
	mostPerDigit   = 10 // besides, because it is a word or more
	mostPerTag     = 50
	mostExtra      = 80
)

// limits returns how much speech the model has to make and may make.
func (s settings) limits(t text) limits {
	most := mostExtra + mostPerLetter*t.letters + mostPerDigit*t.digits + mostPerTag*t.tags
	return limits{
		least:   int(s.shortest * (leastPerLetter*float64(t.letters) + leastPerTag*float64(t.tags))),
		most:    int(math.Ceil(s.longest * float64(most))),
		unstick: s.unstick,
	}
}

// useVoice prepares the voice of a request, unless it is still there from the
// request before.
func (e *engine) useVoice(ctx context.Context, in core.Input, r recording) (note string, err error) {
	key := voiceKey{preset: in.Voice}
	if in.Clone != nil {
		key = voiceKey{clone: in.Clone.ID, recording: r}
	}
	if e.voice != nil && e.voiceKey == key {
		return "", nil
	}
	var v voice
	if in.Clone != nil {
		v, note, err = e.cloner.voice(ctx, in.Clone, r)
	} else {
		v, err = e.preset(in.Voice)
	}
	if err != nil {
		return "", err
	}
	e.voice = nil // until the model knows the new one
	if err := e.model.hear(ctx, v); err != nil {
		return "", err
	}
	e.voice, e.voiceKey = &v, key
	return note, nil
}

func (e *engine) preset(id string) (voice, error) {
	if e.options.Spec.Voice(id) == nil {
		return voice{}, enginekit.UnknownVoice(e.options.Spec, id)
	}
	v, err := builtIn(id)
	if err != nil {
		return v, fmt.Errorf("voice %s: %w", id, err)
	}
	return v, nil
}

// unsupported returns the letters, each once, that the model never learned.
func unsupported(_ *core.ModelSpec, _ core.Choice, text string) []rune { return []rune(foreign(text)) }

func (t text) speakable() bool { return t.tags > 0 || strings.ContainsFunc(t.words, readable) }
