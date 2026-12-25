package styletts

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// rowSize is the number of style numbers: 128 for the sound of the voice and
// 128 for the way it speaks.
const rowSize = 256

// Voice holds one row of style numbers for every length of the text.
type Voice []float32

// ParseVoice reads little-endian 32-bit floats.
func ParseVoice(b []byte) (Voice, error) {
	const rowBytes = 4 * rowSize
	if len(b) == 0 || len(b)%rowBytes != 0 {
		return nil, fmt.Errorf("a voice needs rows of %d bytes, got %d bytes", rowBytes, len(b))
	}
	v := make(Voice, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
		if f := float64(v[i]); math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("the voice contains %v", f)
		}
	}
	return v, nil
}

// row returns row n, or the nearest one there is.
func (v Voice) row(n int) []float32 {
	n = min(max(0, n), len(v)/rowSize-1)
	return v[n*rowSize : (n+1)*rowSize]
}

// Mix averages voices. Weights need not add up to 1.
func Mix(voices []Voice, weights []float64) (Voice, error) {
	if len(voices) == 0 || len(voices) != len(weights) {
		return nil, fmt.Errorf("cannot mix %d voices with %d weights", len(voices), len(weights))
	}
	sum := 0.0
	for _, w := range weights {
		if !(w >= 0) || math.IsInf(w, 0) {
			return nil, fmt.Errorf("a voice cannot have the weight %v", w)
		}
		sum += w
	}
	if sum == 0 {
		return nil, errors.New("every voice of the mix has the weight 0")
	}
	out := make(Voice, len(voices[0]))
	for i, v := range voices {
		if len(v) != len(out) {
			return nil, errors.New("the voices of the mix differ in size")
		}
		share := float32(weights[i] / sum)
		for k, x := range v {
			out[k] += share * x
		}
	}
	return out, nil
}
