// Package pocket runs Pocket TTS by Kyutai (huggingface.co/kyutai/pocket-tts) in
// the ONNX version of btxev3. It is a small language model that writes speech in
// frames of 80 ms, so sound is ready soon after the start. A voice is a stretch
// of encoded speech that it continues, which also makes cloning simple. Every
// language is a bundle of files of its own.
package pocket

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/ort"
)

func init() {
	core.RegisterEngine("pocket", core.EngineType{New: open, Unsupported: unsupported, PerLanguage: true})
}

type engine struct {
	options core.LoadOptions
	model   *model
	cloner  *cloner

	// The last voice, ready to speak. Preparing one takes up to a second.
	voice    *ort.State
	voiceKey voiceKey
}

type voiceKey struct {
	preset, blend, clone string
	recording            recording
}

func open(ctx context.Context, o core.LoadOptions) (core.Engine, error) {
	m, err := openModel(ctx, o)
	if err != nil {
		return nil, fmt.Errorf("loading Pocket TTS: %w", err)
	}
	return &engine{options: o, model: m, cloner: newCloner(o, m.bundle)}, nil
}

func (e *engine) SampleRate(string) int { return e.model.SampleRate }

func (e *engine) Close() error {
	e.voice.Close()
	return e.model.close()
}

func (e *engine) Speak(ctx context.Context, in core.Input, emit func([]float32) error) (core.Trace, error) {
	if in.Language != e.options.Choice.Language {
		return core.Trace{}, fmt.Errorf("pocket: loaded for %s, asked for %s", e.options.Choice.Language, in.Language)
	}
	s := e.settings(in)
	texts, trace := e.read(in.Text(), s)
	if len(texts) == 0 {
		trace.Notes = append(trace.Notes, "There is nothing to say in this part.")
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
	random := enginekit.NewNoise(in.Seed, s.temperature, s.noiseLimit)
	for _, t := range texts {
		seconds, ended, err := e.say(ctx, t, s, random, emit)
		if err != nil {
			return trace, err
		}
		if !ended {
			enginekit.CutOff(&trace, seconds, t.words)
		}
	}
	return trace, nil
}

// settings are the controls in the units of the model.
type settings struct {
	temperature float64
	noiseLimit  float64 // 0 = none
	steps       int
	threshold   float64
	shortest    int     // frames
	tail        int     // frames, or -1 to let the text decide
	longest     float64 // times the usual limit
	partTokens  int
	prepare     bool
	fadeIn      bool
	recording   recording
}

func (e *engine) settings(in core.Input) settings {
	m := e.model
	frames := func(seconds float64) int { return int(math.Round(seconds * m.FrameRate)) }
	return settings{
		temperature: max(0, in.Setting("temperature", 0.3)),
		noiseLimit:  max(0, in.Setting("noise_limit", 0)),
		steps:       max(1, int(math.Round(in.Setting("steps", 1)))),
		threshold:   m.EndThreshold + in.Setting("end_later", 0),
		shortest:    frames(in.Setting("shortest", float64(m.MinSpeechFrames)/m.FrameRate)),
		tail:        int(math.Round(in.Setting("tail", -1))),
		longest:     in.Setting("length_limit", 1),
		partTokens:  max(1, int(math.Round(in.Setting("part_length", float64(m.TokensPerPart))))),
		prepare:     in.Setting("prepare", 1) != 0,
		fadeIn:      in.Setting("fade_in", 1) != 0,
		recording:   recording{seconds: in.Setting("clone_seconds", 10), tidyEnd: in.Setting("clone_tidy", 1) != 0},
	}
}

// useVoice prepares the voice of a request, unless it is still there from the
// request before.
func (e *engine) useVoice(ctx context.Context, in core.Input, r recording) (note string, err error) {
	key := voiceKey{preset: in.Voice}
	switch {
	case in.Clone != nil:
		key = voiceKey{clone: in.Clone.ID, recording: r}
	case len(in.Blend) > 0:
		key = voiceKey{blend: fmt.Sprint(in.Blend)}
	}
	if e.voice != nil && e.voiceKey == key {
		return "", nil
	}
	var v embedding
	switch {
	case in.Clone != nil:
		v, note, err = e.cloner.voice(ctx, in.Clone, r)
	case len(in.Blend) > 0:
		v, err = e.blend(in.Blend)
	default:
		v, err = e.preset(in.Voice)
	}
	if err != nil {
		return "", err
	}
	voice, err := e.model.hear(ctx, v)
	if err != nil {
		return "", err
	}
	e.voice.Close()
	e.voice, e.voiceKey = voice, key
	return note, nil
}

func (e *engine) preset(id string) (embedding, error) {
	if e.options.Spec.Voice(id) == nil {
		return embedding{}, enginekit.UnknownVoice(e.options.Spec, id)
	}
	file, err := enginekit.OnlyFile(e.options, id+".bin")
	if err != nil {
		return embedding{}, err
	}
	v, err := readVoice(file, e.model.Width)
	if err != nil {
		return v, fmt.Errorf("voice %s: %w", id, err)
	}
	return v, nil
}

// blend mixes voices frame by frame, over the length of the shortest one.
func (e *engine) blend(mix []core.VoiceMix) (embedding, error) {
	var voices []embedding
	var weights []float64
	frames := math.MaxInt
	for _, m := range mix {
		if m.Weight == 0 {
			continue
		}
		v, err := e.preset(m.Voice)
		if err != nil {
			return v, err
		}
		voices, weights = append(voices, v), append(weights, m.Weight)
		frames = min(frames, v.frames())
	}
	tables := make([][]float32, len(voices))
	for i, v := range voices {
		tables[i] = v.first(frames).data
	}
	data, err := enginekit.Mix(tables, weights)
	return embedding{e.model.Width, data}, err
}

// text is one part of a text, ready for the model.
type text struct {
	words string
	ids   []int64
}

// read divides a text into parts that the model can manage.
func (e *engine) read(all string, s settings) ([]text, core.Trace) {
	rules := &e.model.textRules
	if !s.prepare {
		rules = &textRules{}
	}
	var out []text
	var trace core.Trace
	var sent []string
	for _, p := range rules.parts(all, e.model.tokenizer, s.partTokens) {
		t := text{words: rules.prepare(p)}
		if !strings.ContainsFunc(t.words, speakable) {
			continue
		}
		t.ids = e.model.tokenizer.encode(t.words)
		out = append(out, t)
		trace.Tokens += len(t.ids)
		sent = append(sent, t.words)
	}
	trace.Sent = strings.Join(sent, "\n")
	if missing := e.model.tokenizer.unread(trace.Sent); missing != "" {
		trace.Notes = append(trace.Notes, "This model does not know these characters, and may misread or skip them: "+missing)
	}
	return out, trace
}

// say speaks one part. It tells how many seconds the model had at most, and
// whether it found the end within them.
func (e *engine) say(ctx context.Context, t text, s settings, random *enginekit.Noise, emit func([]float32) error) (limit float64, ended bool, err error) {
	m := e.model
	embedded, err := m.embed(ctx, t.ids)
	if err != nil {
		return 0, false, err
	}
	l := limits{threshold: s.threshold, shortest: s.shortest, tail: s.tail}
	if l.tail < 0 {
		l.tail = tail(t.words)
		if m.TailFrames != nil {
			l.tail = *m.TailFrames
		}
	}
	room := m.MaxPositions - e.voice.Len() - len(t.ids)
	l.longest = min(room, int(math.Ceil((float64(len(t.ids))/3+2)*m.FrameRate*s.longest)))
	if l.longest < 1 {
		return 0, false, core.Userf(nil, "The recording of this voice is too long to speak with. Use fewer seconds of it.")
	}
	p := part{voice: e.voice, text: embedded, limits: l, noise: random.Fill, steps: s.steps}
	if s.fadeIn {
		emit = enginekit.FadeIn(emit, m.SampleRate/200)
	}
	ended, err = m.speak(ctx, p, emit)
	return float64(l.longest) / m.FrameRate, ended, err
}
