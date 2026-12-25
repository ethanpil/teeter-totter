// Package kokoro runs Kokoro 82M v1.0 (huggingface.co/hexgrad/Kokoro-82M). A
// voice is a small file of style numbers, so any number of voices can be mixed.
package kokoro

import (
	"context"
	"fmt"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/misaki"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/styletts"
)

func init() {
	core.RegisterEngine("kokoro", core.EngineType{New: open, Unsupported: styletts.Unsupported})
}

const (
	longest = 510 // symbols; a voice file has as many rows
	padding = 0   // stands before and after the text

	// The model is never quite silent, at about 0.001.
	silence = 0.003
	keep    = 720 // samples, 30 ms
)

func open(ctx context.Context, o core.LoadOptions) (core.Engine, error) {
	voices := enginekit.Voices{Options: o, Extension: ".bin", Parse: styletts.ParseVoice}
	e, err := styletts.Open(ctx, o, styletts.Recipe{
		Alphabet: misaki.Kokoro,
		Frame:    frame,
		Row:      row,
		Longest:  longest,
		Cut:      func(s styletts.Sound) []float32 { return styletts.Trim(s.PCM, silence, keep) },
		Voice:    voices.Of,
		// Measured: a fifth faster, and 400 MB less at the peak with the small model.
		KeepMemory: true,
	})
	if err != nil {
		return nil, fmt.Errorf("loading Kokoro: %w", err)
	}
	return e, nil
}

func frame(ids []int64) []int64 {
	return append(append([]int64{padding}, ids...), padding)
}

// row is the one for the text without padding, counted from 1.
func row(framed int) int { return framed - 2 - 1 }
