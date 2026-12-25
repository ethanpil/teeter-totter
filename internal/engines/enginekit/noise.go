package enginekit

import (
	"math"
	"math/rand/v2"
)

// Noise is what a model makes its frames from. The same seed gives the same sound.
type Noise struct {
	random *rand.Rand
	spread float64
	limit  float64 // the largest value, or 0
}

// NewNoise takes a temperature, which is the variance, and the largest value that
// may occur, or 0.
func NewNoise(seed int64, temperature, limit float64) *Noise {
	return &Noise{rand.New(rand.NewPCG(uint64(seed), 0)), math.Sqrt(temperature), limit}
}

func (n *Noise) Fill(frame []float32) {
	for i := range frame {
		frame[i] = float32(n.next())
	}
}

// next draws again when a value is beyond the limit. A limit far below the
// spread would need very many draws, so it gives up in the end.
func (n *Noise) next() float64 {
	for range 100 {
		v := n.spread * n.random.NormFloat64()
		if n.limit == 0 || math.Abs(v) <= n.limit {
			return v
		}
	}
	return 0
}
