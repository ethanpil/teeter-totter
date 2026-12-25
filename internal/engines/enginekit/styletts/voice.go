package styletts

import (
	"fmt"

	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
)

// rowSize is the number of style numbers: 128 for the sound of the voice and
// 128 for the way it speaks.
const rowSize = 256

// ParseVoice reads a voice: rows of little-endian 32-bit floats, one for every
// length of the text.
func ParseVoice(b []byte) ([]float32, error) {
	const rowBytes = 4 * rowSize
	if len(b) == 0 || len(b)%rowBytes != 0 {
		return nil, fmt.Errorf("a voice needs rows of %d bytes, got %d bytes", rowBytes, len(b))
	}
	return enginekit.Floats(b)
}

// row returns row n of a voice, or the nearest one there is.
func row(voice []float32, n int) []float32 {
	n = min(max(0, n), len(voice)/rowSize-1)
	return voice[n*rowSize : (n+1)*rowSize]
}
