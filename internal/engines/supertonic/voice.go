package supertonic

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/styletts"
)

// A voice is two tables of style numbers, one for the sound and one for the
// pace. They are kept in one slice, so that voices can be mixed as a whole.
const (
	soundRows, soundColumns = 50, 256
	paceRows, paceColumns   = 8, 16

	soundSize = soundRows * soundColumns
	paceSize  = paceRows * paceColumns
)

type voice = styletts.Voice

func soundOf(v voice) []float32 { return v[:soundSize] }
func paceOf(v voice) []float32  { return v[soundSize:] }

type voices struct {
	spec   *core.ModelSpec
	file   func(path string) (string, error)
	loaded map[string]voice
}

// of returns the voice, or the mix of voices, of a request.
func (v *voices) of(in core.Input) (voice, error) {
	if len(in.Blend) == 0 {
		return v.load(in.Voice)
	}
	parts := make([]voice, len(in.Blend))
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

func (v *voices) load(id string) (voice, error) {
	if known := v.loaded[id]; known != nil {
		return known, nil
	}
	if v.spec.Voice(id) == nil {
		return nil, styletts.UnknownVoice(v.spec, id)
	}
	path, err := v.file("voices/" + id + ".json")
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	fresh, err := parseVoice(b)
	if err != nil {
		return nil, fmt.Errorf("voice %s: %w", id, err)
	}
	v.loaded[id] = fresh
	return fresh, nil
}

func parseVoice(b []byte) (voice, error) {
	var file struct {
		Sound rows `json:"style_ttl"`
		Pace  rows `json:"style_dp"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		return nil, err
	}
	v, err := file.Sound.appendTo(nil, soundRows, soundColumns)
	if err != nil {
		return nil, fmt.Errorf("style_ttl: %w", err)
	}
	if v, err = file.Pace.appendTo(v, paceRows, paceColumns); err != nil {
		return nil, fmt.Errorf("style_dp: %w", err)
	}
	return v, nil
}

type rows struct {
	Data [][][]float32 `json:"data"`
}

func (r rows) appendTo(v voice, count, columns int) (voice, error) {
	if len(r.Data) != 1 || len(r.Data[0]) != count {
		return nil, fmt.Errorf("want 1 table of %d rows", count)
	}
	for _, row := range r.Data[0] {
		if len(row) != columns {
			return nil, fmt.Errorf("want rows of %d numbers, got %d", columns, len(row))
		}
		v = append(v, row...)
	}
	return v, nil
}
