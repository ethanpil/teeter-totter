package ort

import "math"

// DecodeFloat16 widens half-precision numbers; dst must be as long as src needs.
func DecodeFloat16(dst []float32, src []uint16) {
	for i := range dst {
		dst[i] = fromFloat16(src[i])
	}
}

// EncodeFloat16 narrows to half precision, rounding to the nearest value.
// Anything beyond ±65504 becomes infinite.
func EncodeFloat16(dst []uint16, src []float32) {
	for i, v := range src {
		dst[i] = toFloat16(v)
	}
}

func fromFloat16(h uint16) float32 {
	sign := uint32(h&0x8000) << 16
	exp := uint32(h>>10) & 0x1F
	frac := uint32(h & 0x3FF)
	switch exp {
	case 0: // zero or subnormal: frac * 2^-24
		f := float32(frac) * (1.0 / (1 << 24))
		return math.Float32frombits(math.Float32bits(f) | sign)
	case 0x1F: // infinity or NaN
		return math.Float32frombits(sign | 0x7F800000 | frac<<13)
	}
	return math.Float32frombits(sign | (exp+127-15)<<23 | frac<<13)
}

func toFloat16(f float32) uint16 {
	bits := math.Float32bits(f)
	sign := uint16(bits>>16) & 0x8000
	bits &= 0x7FFFFFFF
	switch {
	case bits > 0x7F800000: // NaN
		return sign | 0x7E00
	case bits >= 0x477FF000: // 65520 and up rounds to infinity
		return sign | 0x7C00
	case bits < 0x38800000: // below 2^-14: subnormal, in units of 2^-24
		return sign | uint16(math.RoundToEven(float64(math.Float32frombits(bits))*(1<<24)))
	}
	h := (bits - (127-15)<<23) >> 13
	rest := bits & 0x1FFF
	if rest > 0x1000 || (rest == 0x1000 && h&1 == 1) {
		h++ // may carry into the exponent, which is right
	}
	return sign | uint16(h)
}
