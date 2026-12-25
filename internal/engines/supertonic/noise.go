package supertonic

import "math"

// noise returns n normally distributed numbers that depend only on the seed:
// SplitMix64 with a Box-Muller transform. A seed must keep its meaning, because
// clips are made again from it.
func noise(seed uint64, n int) []float32 {
	const step = 0x9E3779B97F4A7C15
	state := seed
	uniform := func() float64 {
		state += step
		z := state
		z = (z ^ z>>30) * 0xBF58476D1CE4E5B9
		z = (z ^ z>>27) * 0x94D049BB133111EB
		z ^= z >> 31
		return float64(z>>11) / (1 << 53)
	}
	out := make([]float32, n+n%2)
	for i := 0; i < len(out); i += 2 {
		radius := math.Sqrt(-2 * math.Log(1-uniform()))
		angle := 2 * math.Pi * uniform()
		out[i], out[i+1] = float32(radius*math.Cos(angle)), float32(radius*math.Sin(angle))
	}
	return out[:n]
}
