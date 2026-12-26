package enginekit

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// Voices reads the voices of a model that keeps each one as a list of numbers in
// the file voices/<id><Extension>, and mixes them.
type Voices struct {
	Options   core.LoadOptions
	Extension string
	Parse     func(file []byte) ([]float32, error)
	// Finish, if there is one, corrects a mix. shares add up to 1.
	Finish func(mix []float32, voices [][]float32, shares []float64)

	loaded map[string][]float32
}

// Of returns the voice, or the mix of voices, of a request. It must not be changed.
func (v *Voices) Of(in core.Input) ([]float32, error) {
	if len(in.Blend) == 0 {
		return v.load(in.Voice)
	}
	parts := make([][]float32, len(in.Blend))
	weights := make([]float64, len(in.Blend))
	for i, m := range in.Blend {
		var err error
		if parts[i], err = v.load(m.Voice); err != nil {
			return nil, err
		}
		weights[i] = m.Weight
	}
	mix, err := Mix(parts, weights)
	if err != nil || v.Finish == nil {
		return mix, err
	}
	sum := 0.0
	for _, w := range weights {
		sum += w
	}
	for i := range weights {
		weights[i] /= sum
	}
	v.Finish(mix, parts, weights)
	return mix, nil
}

func (v *Voices) load(id string) ([]float32, error) {
	if known := v.loaded[id]; known != nil {
		return known, nil
	}
	if v.Options.Spec.Voice(id) == nil {
		return nil, UnknownVoice(v.Options.Spec, id)
	}
	file, err := v.Options.File("voices/" + id + v.Extension)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	voice, err := v.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("voice %s: %w", id, err)
	}
	if v.loaded == nil {
		v.loaded = map[string][]float32{}
	}
	v.loaded[id] = voice
	return voice, nil
}

// UnknownVoice is the error for a voice that a model does not have.
func UnknownVoice(spec *core.ModelSpec, id string) error {
	return core.Userf(fmt.Errorf("%s has no voice %q", spec.ID, id), "This voice isn't available. Choose another voice.")
}

// UnknownLanguage is the error for a language that a model does not speak.
func UnknownLanguage(spec *core.ModelSpec, code string) error {
	return core.Userf(fmt.Errorf("%s has no language %q", spec.ID, code), "%s doesn't speak this language. Choose another language or model.", spec.Name)
}

// Mix averages voices of the same length. Weights need not add up to 1.
func Mix(voices [][]float32, weights []float64) ([]float32, error) {
	sum, err := checkMix(voices, weights)
	if err != nil {
		return nil, core.Userf(err, "These voices can't be blended. Choose other voices.")
	}
	out := make([]float32, len(voices[0]))
	for i, v := range voices {
		share := float32(weights[i] / sum)
		for k, x := range v {
			out[k] += share * x
		}
	}
	return out, nil
}

func checkMix(voices [][]float32, weights []float64) (sum float64, err error) {
	if len(voices) == 0 || len(voices) != len(weights) {
		return 0, fmt.Errorf("cannot mix %d voices with %d weights", len(voices), len(weights))
	}
	for i, w := range weights {
		if !(w >= 0) || math.IsInf(w, 0) {
			return 0, fmt.Errorf("a voice cannot have the weight %v", w)
		}
		if len(voices[i]) != len(voices[0]) {
			return 0, errors.New("the voices of the mix differ in size")
		}
		sum += w
	}
	if sum == 0 {
		return 0, errors.New("every voice of the mix has the weight 0")
	}
	return sum, nil
}

// Floats reads little-endian 32-bit numbers. All of them must be finite.
func Floats(b []byte) ([]float32, error) {
	if len(b)%4 != 0 {
		return nil, fmt.Errorf("%d bytes are no list of 32-bit numbers", len(b))
	}
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out, Finite(out)
}

// Finite returns an error if a list has something in it that is not a number.
func Finite(list []float32) error {
	for _, v := range list {
		if f := float64(v); math.IsNaN(f) || math.IsInf(f, 0) {
			return fmt.Errorf("there is %v among the numbers", v)
		}
	}
	return nil
}
