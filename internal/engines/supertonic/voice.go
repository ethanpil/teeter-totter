package supertonic

import (
	"encoding/json"
	"fmt"
)

// A voice is two tables of style numbers, one for the sound and one for the
// pace. They are kept in one slice, so that voices can be mixed as a whole.
const (
	soundRows, soundColumns = 50, 256
	paceRows, paceColumns   = 8, 16

	soundSize = soundRows * soundColumns
	paceSize  = paceRows * paceColumns
)

func soundOf(voice []float32) []float32 { return voice[:soundSize] }
func paceOf(voice []float32) []float32  { return voice[soundSize:] }

func parseVoice(b []byte) ([]float32, error) {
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

func (r rows) appendTo(v []float32, count, columns int) ([]float32, error) {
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
