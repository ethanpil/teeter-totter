// Package kitten runs Kitten TTS 2 Nano (huggingface.co/KittenML/kitten-tts-2-nano).
// Every language is a model of its own with a file that holds all its voices.
package kitten

import (
	"context"
	"fmt"
	"math"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/misaki"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/styletts"
)

func init() {
	core.RegisterEngine("kitten", core.EngineType{New: open, Unsupported: styletts.Unsupported, PerLanguage: true})
}

const (
	padding = 0
	end     = 10
	longest = 509 // symbols, so that the text with its three marks fits in 512
)

func open(ctx context.Context, o core.LoadOptions) (core.Engine, error) {
	file, err := enginekit.OnlyFile(o, "*.npz")
	if err != nil {
		return nil, fmt.Errorf("loading Kitten: %w", err)
	}
	voices, err := readVoices(file)
	if err != nil {
		return nil, fmt.Errorf("loading the Kitten voices: %w", err)
	}
	e, err := styletts.Open(ctx, o, styletts.Recipe{
		Alphabet: misaki.Kitten,
		Frame:    frame,
		Row:      func(framed int) int { return framed - 1 },
		Longest:  longest,
		Cut:      cut,
		Voice: func(in core.Input) ([]float32, error) {
			if in.Language != o.Choice.Language {
				return nil, fmt.Errorf("kitten: loaded for %s, asked for %s", o.Choice.Language, in.Language)
			}
			if v := voices[in.Voice]; v != nil {
				return v, nil
			}
			return nil, enginekit.UnknownVoice(o.Spec, in.Voice)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("loading Kitten: %w", err)
	}
	return e, nil
}

func frame(ids []int64) []int64 {
	return append(append([]int64{padding}, ids...), end, padding)
}

// cut removes the sound of the first and last mark of the text except for one
// frame each, as the makers do between parts.
func cut(s styletts.Sound) []float32 {
	frames := int64(0)
	for _, d := range s.Durations {
		frames += d
	}
	if frames <= 0 {
		return s.PCM
	}
	perFrame := int(math.Round(float64(len(s.PCM)) / float64(frames)))
	from := int(max(0, s.Durations[0]-1)) * perFrame
	to := len(s.PCM) - int(max(0, s.Durations[len(s.Durations)-1]-1))*perFrame
	if to-from <= perFrame {
		return s.PCM
	}
	return s.PCM[from:to]
}
