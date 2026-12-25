package sound

import "math"

// The filter is a sinc under a Kaiser window. It reaches over sincHalf zero
// crossings to each side and passes about 88 % of the smaller of the two bands;
// what would fold back is at least 90 dB down.
const (
	sincHalf   = 48
	sincSteps  = 512 // table entries per zero crossing; interpolated in between
	sincCutoff = 0.94
	kaiserBeta = 9.0
)

var sincTable = makeSincTable()

func makeSincTable() []float32 {
	t := make([]float32, sincHalf*sincSteps+2) // the last entries are zero
	for i := range sincHalf * sincSteps {
		x := float64(i) / sincSteps
		w := x / sincHalf
		v := bessel0(kaiserBeta*math.Sqrt(1-w*w)) / bessel0(kaiserBeta)
		if i > 0 {
			v *= math.Sin(math.Pi*x) / (math.Pi * x)
		}
		t[i] = float32(v)
	}
	return t
}

// bessel0 is the modified Bessel function of the first kind, order 0.
func bessel0(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1.0; term > sum*1e-17; k++ {
		term *= (x / (2 * k)) * (x / (2 * k))
		sum += term
	}
	return sum
}

// Resample converts sound from one sample rate to another. The result has no
// delay and lasts as long as the input. With equal rates it returns pcm itself.
func Resample(pcm []float32, from, to int) []float32 {
	if from == to || len(pcm) == 0 {
		return pcm
	}
	if from <= 0 || to <= 0 {
		panic("sound: bad sample rate")
	}
	n := (int64(len(pcm))*int64(to) + int64(from) - 1) / int64(from)
	out := make([]float32, n)
	// Going down, the filter must cut at the new, lower limit: it gets wider.
	scale := sincCutoff * min(1, float64(to)/float64(from))
	reach := int64(math.Ceil(sincHalf / scale))
	for i := range out {
		at := int64(i) * int64(from) // position in units of 1/to input samples
		whole, frac := at/int64(to), float64(at%int64(to))/float64(to)
		var sum float64
		for k := max(0, whole-reach); k <= min(int64(len(pcm))-1, whole+reach+1); k++ {
			sum += float64(pcm[k]) * sinc(math.Abs(float64(k-whole)-frac)*scale)
		}
		out[i] = float32(sum * scale)
	}
	return out
}

// sinc reads the windowed sinc at x zero crossings from its centre.
func sinc(x float64) float64 {
	if x >= sincHalf {
		return 0
	}
	x *= sincSteps
	i := int(x)
	a, b := float64(sincTable[i]), float64(sincTable[i+1])
	return a + (b-a)*(x-float64(i))
}
