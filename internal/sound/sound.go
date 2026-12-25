// Package sound plays, records, reads, writes and measures mono sound. Samples
// are float32 between -1 and 1 unless a name says otherwise.
//
// Files that need cgo carry a build tag, so the plain parts (WAV, resampling,
// loudness) also work without it.
package sound

import "math"

// fullScale is 1.0 in 16 bits, for reading and writing alike: a file that is
// read and written again must not change.
const fullScale = 1 << 15

// ToInt16 converts one sample to 16 bits, clipping what is out of range.
func ToInt16(v float32) int16 {
	switch {
	case v != v: // NaN
		return 0
	case v >= 1:
		return math.MaxInt16
	case v <= -1:
		return math.MinInt16
	}
	return int16(min(math.RoundToEven(float64(v)*fullScale), math.MaxInt16))
}
