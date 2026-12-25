package sound

import "math"

// Silence is what the functions below return for sound without any level.
var Silence = math.Inf(-1)

// Decibels converts an amplitude (1 = full scale) to dBFS.
func Decibels(amplitude float64) float64 { return 20 * math.Log10(amplitude) }

// Amplitude converts decibels to an amplitude factor.
func Amplitude(db float64) float64 { return math.Pow(10, db/20) }

// Peak returns the largest absolute sample.
func Peak(pcm []float32) float32 {
	var peak float32
	for _, v := range pcm {
		peak = max(peak, v, -v)
	}
	return peak
}

// RMS returns the root mean square, a plain measure of level.
func RMS(pcm []float32) float64 {
	if len(pcm) == 0 {
		return 0
	}
	var sum float64
	for _, v := range pcm {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(len(pcm)))
}

// Loudness returns the integrated loudness of mono sound in LUFS (ITU-R
// BS.1770-4): how loud people hear it, leaving out pauses. Sound shorter than
// 0.4 s is measured as one block.
func Loudness(pcm []float32, sampleRate int) float64 {
	powers := blockPowers(kWeight(pcm, sampleRate), sampleRate)
	// First leave out near silence, then whatever is 10 LU below the average.
	loud := meanAbove(powers, blockPower(-70))
	return blockLoudness(meanAbove(powers, max(blockPower(-70), loud/10)))
}

func blockLoudness(power float64) float64 { return -0.691 + 10*math.Log10(power) }
func blockPower(lufs float64) float64     { return math.Pow(10, (lufs+0.691)/10) }

func meanAbove(powers []float64, threshold float64) float64 {
	sum, n := 0.0, 0
	for _, p := range powers {
		if p > threshold {
			sum += p
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// blockPowers returns the mean square of 400 ms blocks, one every 100 ms.
func blockPowers(pcm []float64, rate int) []float64 {
	size, hop := rate*4/10, max(1, rate/10)
	if len(pcm) == 0 {
		return nil
	}
	size = max(1, min(size, len(pcm)))
	var out []float64
	for at := 0; at+size <= len(pcm); at += hop {
		var sum float64
		for _, v := range pcm[at : at+size] {
			sum += v * v
		}
		out = append(out, sum/float64(size))
	}
	return out
}

// Levels returns the level of each frame of so many samples in LUFS, without the
// gating of Loudness: silence is Silence. An unfinished frame at the end is left
// out.
func Levels(pcm []float32, sampleRate, frame int) []float64 {
	k := newKWeighting(sampleRate)
	out := make([]float64, len(pcm)/frame)
	for i := range out {
		var sum float64
		for _, v := range pcm[i*frame : (i+1)*frame] {
			w := k.next(v)
			sum += w * w
		}
		out[i] = blockLoudness(sum / float64(frame))
	}
	return out
}

func kWeight(pcm []float32, sampleRate int) []float64 {
	k := newKWeighting(sampleRate)
	out := make([]float64, len(pcm))
	for i, v := range pcm {
		out[i] = k.next(v)
	}
	return out
}

// kWeighting is the two filters of BS.1770: a high shelf for the effect of the
// head and a high-pass. The standard lists coefficients for 48 kHz only; these
// are the analog filters behind them, as used by libebur128.
type kWeighting struct{ shelf, highPass biquad }

func newKWeighting(sampleRate int) kWeighting {
	return kWeighting{headShelf(float64(sampleRate)), lowCut(float64(sampleRate))}
}

func (k *kWeighting) next(v float32) float64 { return k.highPass.next(k.shelf.next(float64(v))) }

func headShelf(rate float64) biquad {
	const f0, gain, q = 1681.974450955533, 3.999843853973347, 0.7071752369554196
	k := math.Tan(math.Pi * f0 / rate)
	vh := math.Pow(10, gain/20)
	vb := math.Pow(vh, 0.4996667741545416)
	a0 := 1 + k/q + k*k
	return biquad{
		b0: (vh + vb*k/q + k*k) / a0, b1: 2 * (k*k - vh) / a0, b2: (vh - vb*k/q + k*k) / a0,
		a1: 2 * (k*k - 1) / a0, a2: (1 - k/q + k*k) / a0,
	}
}

func lowCut(rate float64) biquad {
	const f0, q = 38.13547087602444, 0.5003270373238773
	k := math.Tan(math.Pi * f0 / rate)
	a0 := 1 + k/q + k*k
	return biquad{b0: 1, b1: -2, b2: 1, a1: 2 * (k*k - 1) / a0, a2: (1 - k/q + k*k) / a0}
}

// biquad is a second-order filter in transposed direct form II.
type biquad struct{ b0, b1, b2, a1, a2, z1, z2 float64 }

func (f *biquad) next(x float64) float64 {
	y := f.b0*x + f.z1
	f.z1 = f.b1*x - f.a1*y + f.z2
	f.z2 = f.b2*x - f.a2*y
	return y
}
