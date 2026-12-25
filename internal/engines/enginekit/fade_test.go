package enginekit

import (
	"math"
	"testing"
)

func TestFadeIn(t *testing.T) {
	var got []float32
	emit := FadeIn(func(pcm []float32) error { got = append(got, pcm...); return nil }, 4)
	for _, pcm := range [][]float32{{1, 1}, {1, 1, 1}, {1}} {
		if err := emit(pcm); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []float32{0, 0.1464, 0.5, 0.8536, 1, 1} {
		if math.Abs(float64(got[i]-want)) > 1e-4 {
			t.Errorf("got %v", got)
			break
		}
	}
}
