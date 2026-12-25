// Package kokoro runs Kokoro 82M v1.0 (huggingface.co/hexgrad/Kokoro-82M). A
// voice is a small file of style numbers, so any number of voices can be mixed.
package kokoro

import (
	"context"
	"fmt"
	"os"

	"github.com/ethanpil/teeter-totter/internal/core"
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
	v := voices{spec: o.Spec, file: o.File, loaded: map[string]styletts.Voice{}}
	e, err := styletts.Open(ctx, o, styletts.Recipe{
		Alphabet: misaki.Kokoro,
		Frame:    frame,
		Row:      row,
		Longest:  longest,
		Cut:      func(s styletts.Sound) []float32 { return styletts.Trim(s.PCM, silence, keep) },
		Voice:    v.of,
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

type voices struct {
	spec   *core.ModelSpec
	file   func(path string) (string, error)
	loaded map[string]styletts.Voice
}

func (v *voices) of(in core.Input) (styletts.Voice, error) {
	if len(in.Blend) == 0 {
		return v.load(in.Voice)
	}
	parts := make([]styletts.Voice, len(in.Blend))
	weights := make([]float64, len(in.Blend))
	for i, m := range in.Blend {
		var err error
		if parts[i], err = v.load(m.Voice); err != nil {
			return nil, err
		}
		weights[i] = m.Weight
	}
	mix, err := styletts.Mix(parts, weights)
	if err != nil {
		return nil, core.Userf(err, "These voices cannot be mixed. Give at least one of them a share above 0.")
	}
	return mix, nil
}

func (v *voices) load(id string) (styletts.Voice, error) {
	if voice := v.loaded[id]; voice != nil {
		return voice, nil
	}
	if v.spec.Voice(id) == nil {
		return nil, styletts.UnknownVoice(v.spec, id)
	}
	path, err := v.file("voices/" + id + ".bin")
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	voice, err := styletts.ParseVoice(b)
	if err != nil {
		return nil, fmt.Errorf("voice %s: %w", id, err)
	}
	v.loaded[id] = voice
	return voice, nil
}
