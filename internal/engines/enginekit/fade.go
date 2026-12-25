package enginekit

import "math"

// FadeIn softens the first samples of a part, for models that begin with a click.
func FadeIn(emit func([]float32) error, samples int) func([]float32) error {
	at := 0
	return func(pcm []float32) error {
		for i := 0; i < len(pcm) && at < samples; i++ {
			pcm[i] *= float32(0.5 - 0.5*math.Cos(math.Pi*float64(at)/float64(samples)))
			at++
		}
		return emit(pcm)
	}
}
