package styletts

// fade softens both ends for 5 ms at 24 kHz, so that a cut does not click.
func fade(pcm []float32) {
	n := min(120, len(pcm)/8)
	for i := range n {
		gain := float32(i) / float32(n)
		pcm[i] *= gain
		pcm[len(pcm)-1-i] *= gain
	}
}

func clip(pcm []float32) {
	for i, x := range pcm {
		pcm[i] = min(max(x, -1), 1)
	}
}

// Trim cuts what is quieter than floor from both ends, except for the last pad
// samples next to the speech.
func Trim(pcm []float32, floor float32, pad int) []float32 {
	loud := func(x float32) bool { return x > floor || x < -floor }
	from, to := 0, len(pcm)
	for from < to && !loud(pcm[from]) {
		from++
	}
	for to > from && !loud(pcm[to-1]) {
		to--
	}
	if from == to {
		return nil
	}
	return pcm[max(0, from-pad):min(len(pcm), to+pad)]
}
