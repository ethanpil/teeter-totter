// Package phonon runs Phonon 31M by Gradium (huggingface.co/gradium/phonon-31m-en)
// in the ONNX version of onnx-community. It is a very small language model that
// writes English speech in frames of 80 ms, so sound is ready almost at once. A
// voice is a stretch of encoded speech that it continues.
package phonon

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
	core.RegisterEngine("phonon", core.EngineType{New: open, Unsupported: unsupported})
}

type engine struct {
	model  *model
	voices enginekit.Voices

	// The last voice, ready to speak.
	voice    *ort.State
	voiceKey string
}

func open(ctx context.Context, o core.LoadOptions) (core.Engine, error) {
	m, err := openModel(ctx, o)
	if err != nil {
		return nil, fmt.Errorf("loading Phonon: %w", err)
	}
	return &engine{model: m, voices: enginekit.Voices{Options: o, Extension: ".bin", Parse: parseVoice, Finish: liven}}, nil
}

func (e *engine) SampleRate(string) int { return sampleRate }

func (e *engine) Close() error {
	e.voice.Close()
	return e.model.close()
}

func (e *engine) Speak(ctx context.Context, in core.Input, emit func([]float32) error) (core.Trace, error) {
	s := readSettings(in)
	texts := e.model.tokenizer.read(in.Text(), s.text)
	trace := e.describe(texts)
	if len(texts) == 0 {
		return trace, nil
	}
	began := time.Now()
	err := e.useVoice(ctx, in)
	trace.PrepareSecs = time.Since(began).Seconds()
	if err != nil {
		return trace, err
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

func (e *engine) describe(texts []text) core.Trace {
	var trace core.Trace
	var sent []string
	for _, t := range texts {
		sent = append(sent, t.words)
		trace.Tokens += len(t.ids)
	}
	trace.Sent = strings.Join(sent, "\n")
	if len(texts) == 0 {
		trace.Notes = append(trace.Notes, "There is nothing to say in this part.")
	}
	if missing := e.model.tokenizer.unread(trace.Sent); missing != "" {
		trace.Notes = append(trace.Notes, "This model does not know these characters, and may misread or skip them: "+missing)
	}
	return trace
}

// settings are the controls in the units of the model.
type settings struct {
	text        textRules
	pace        float32
	temperature float64
	noiseLimit  float64 // 0 = none
	threshold   float64
	tail        int     // frames, or -1 to let the text decide
	longest     float64 // times the usual limit
	fadeIn      bool
}

func readSettings(in core.Input) settings {
	return settings{
		text: textRules{
			normalize:  in.Setting("normalize", 1) != 0,
			prepare:    in.Setting("prepare", 1) != 0,
			partTokens: max(1, int(math.Round(in.Setting("part_length", partTokens)))),
		},
		pace:        pace(in.Setting("speed", 1)),
		temperature: max(0, in.Setting("temperature", 0.3)),
		noiseLimit:  max(0, in.Setting("noise_limit", 0)),
		threshold:   endThreshold + in.Setting("end_later", 0),
		tail:        int(math.Round(in.Setting("tail", -1))),
		longest:     in.Setting("length_limit", 1),
		fadeIn:      in.Setting("fade_in", 1) != 0,
	}
}

// paces holds what the model calls the change of duration, for the speeds that
// come out: averages of 18 texts with six voices. Beyond the ends, speech gets no
// faster or slower, and words begin to go missing.
var paces = []struct{ speed, pace float64 }{
	{0.85, 0.5}, {0.87, 0.3}, {0.89, 0.2}, {0.93, 0.1}, {1, 0},
	{1.11, -0.1}, {1.18, -0.2}, {1.25, -0.3}, {1.30, -0.4}, {1.33, -0.5},
}

func pace(speed float64) float32 {
	if speed <= paces[0].speed {
		return float32(paces[0].pace)
	}
	for i, b := range paces[1:] {
		if a := paces[i]; speed <= b.speed {
			return float32(a.pace + (b.pace-a.pace)*(speed-a.speed)/(b.speed-a.speed))
		}
	}
	return float32(paces[len(paces)-1].pace)
}

// useVoice prepares the voice of a request, unless it is still there from the
// request before.
func (e *engine) useVoice(ctx context.Context, in core.Input) error {
	key := in.Voice
	if len(in.Blend) > 0 {
		key = fmt.Sprint(in.Blend)
	}
	if e.voice != nil && e.voiceKey == key {
		return nil
	}
	data, err := e.voices.Of(in)
	if err != nil {
		return err
	}
	voice, err := e.model.hear(ctx, data)
	if err != nil {
		return err
	}
	e.voice.Close()
	e.voice, e.voiceKey = voice, key
	return nil
}

// voiceFrames is the length of every voice: ten seconds.
const voiceFrames = 125

func parseVoice(b []byte) ([]float32, error) {
	if want := 4 * voiceWidth * voiceFrames; len(b) != want {
		return nil, fmt.Errorf("the file has %d bytes, want %d", len(b), want)
	}
	return enginekit.Floats(b)
}

// liven makes a mix vary as much over time as its voices do. An average varies much
// less, because loud and quiet moments fall together, and with such a voice the
// model often leaves out the last of a few very short sentences.
func liven(mix []float32, voices [][]float32, shares []float64) {
	for from := 0; from < len(mix); from += voiceFrames {
		to := from + voiceFrames
		want := 0.0
		for i, v := range voices {
			_, s := spread(v[from:to])
			want += shares[i] * s
		}
		row := mix[from:to]
		mean, has := spread(row)
		if has == 0 {
			continue
		}
		for i, x := range row {
			row[i] = float32(float64(x) + (want/has-1)*(float64(x)-mean))
		}
	}
}

// spread returns the mean and the standard deviation.
func spread(row []float32) (mean, deviation float64) {
	for _, x := range row {
		mean += float64(x)
	}
	mean /= float64(len(row))
	for _, x := range row {
		deviation += (float64(x) - mean) * (float64(x) - mean)
	}
	return mean, math.Sqrt(deviation / float64(len(row)))
}

// say speaks one part. It tells how many seconds the model had at most, and
// whether it found the end within them.
func (e *engine) say(ctx context.Context, t text, s settings, random *enginekit.Noise, emit func([]float32) error) (limit float64, ended bool, err error) {
	l := limits{threshold: s.threshold, tail: s.tail, longest: max(1, int(math.Ceil(float64(usualFrames(len(t.ids)))*s.longest)))}
	if l.tail < 0 {
		l.tail = tail(t.words)
	}
	if s.fadeIn {
		emit = enginekit.FadeIn(emit, sampleRate/50)
	}
	ended, err = e.model.speak(ctx, part{voice: e.voice, ids: t.ids, limits: l, noise: random.Fill, pace: s.pace}, emit)
	return float64(l.longest*frameSamples) / sampleRate, ended, err
}

// usualFrames is the limit of the makers: a third of a second for every token,
// and two seconds more.
func usualFrames(tokens int) int { return (25*tokens + 150 + 5) / 6 }

// tail is how many frames the makers let the model go on after it has found the
// end: short texts get more.
func tail(words string) int {
	if len(strings.Fields(words)) <= 4 {
		return 3
	}
	return 1
}
