package supertonic

import "math"

const (
	frameLength = sampleRate / 200 // 5 ms

	// Good speech fades out before the silence at the end. Where the last sound is
	// louder than cutOff, measured against the loudest one, it stops short.
	inaudible = 0.0056 // -45 dB
	cutOff    = 0.0316 // -30 dB

	almostSilent = 0.005 // speech has a level of about 0.045
)

// complaint says what seems to be wrong with the sound, or "".
func complaint(pcm []float32) string {
	switch {
	case level(pcm) < almostSilent:
		return "This part is almost silent. Make it again with another seed."
	case stopsShort(pcm):
		return "This part may stop too suddenly. If you hear that, make it again with another seed."
	}
	return ""
}

func stopsShort(pcm []float32) bool {
	peak := 0.0
	for _, x := range pcm {
		peak = max(peak, math.Abs(float64(x)))
	}
	for end := len(pcm); end >= frameLength; end -= frameLength {
		if last := level(pcm[end-frameLength:end]) / peak; last > inaudible {
			return last > cutOff
		}
	}
	return false
}

func level(pcm []float32) float64 {
	sum := 0.0
	for _, x := range pcm {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum / float64(max(1, len(pcm))))
}

func clip(pcm []float32) {
	for i, x := range pcm {
		pcm[i] = min(max(x, -1), 1)
	}
}
