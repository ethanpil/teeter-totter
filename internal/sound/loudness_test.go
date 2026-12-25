package sound

import (
	"math"
	"slices"
	"testing"
)

func TestLoudness(t *testing.T) {
	silence := func(n int) []float32 { return make([]float32, n) }
	for _, rate := range []int{16000, 22050, 24000, 44100, 48000} {
		full := tone(997, rate, rate*4, 1)
		quiet := tone(997, rate, rate*4, Amplitude(-20))
		for name, tt := range map[string]struct {
			pcm  []float32
			want float64
		}{
			// EBU Tech 3341: a full-scale 997 Hz tone in one channel is -3.01 LUFS.
			"full scale":        {full, -3.01},
			"20 dB lower":       {quiet, -23.01},
			"pauses left out":   {slices.Concat(quiet, silence(rate*10), quiet), -23.01},
			"quiet part":        {slices.Concat(full, quiet), -3.01},
			"shorter than 0.4s": {full[:rate/10], -3.01},
		} {
			if got := Loudness(tt.pcm, rate); math.Abs(got-tt.want) > 0.3 {
				t.Errorf("%d Hz, %s: %.2f LUFS, want %.2f", rate, name, got, tt.want)
			}
		}
		if got := Loudness(silence(rate), rate); got != Silence {
			t.Errorf("silence: %f", got)
		}
	}
	if got := Loudness(nil, 24000); got != Silence {
		t.Errorf("nothing: %f", got)
	}
}

func TestLevels(t *testing.T) {
	pcm := []float32{0.1, -0.5, 0.3}
	if Peak(pcm) != 0.5 || Peak(nil) != 0 {
		t.Error("Peak")
	}
	if got := RMS(tone(100, 8000, 8000, 1)); math.Abs(got-math.Sqrt2/2) > 1e-6 {
		t.Error("RMS", got)
	}
	if got := Decibels(Amplitude(-6)); math.Abs(got+6) > 1e-9 {
		t.Error("Decibels", got)
	}
}

func TestFrameLevels(t *testing.T) {
	const rate = 16000
	pcm := slices.Concat(tone(997, rate, rate, 1), make([]float32, rate), tone(997, rate, rate+10, Amplitude(-20)))
	got := Levels(pcm, rate, rate/2)
	if len(got) != 6 {
		t.Fatal(got)
	}
	for i, want := range map[int]float64{0: -3.01, 1: -3.01, 4: -23.01, 5: -23.01} {
		if math.Abs(got[i]-want) > 0.3 {
			t.Errorf("frame %d: %.2f LUFS, want %.2f", i, got[i], want)
		}
	}
	if got[3] > -100 { // the filter still rings in the frame before
		t.Errorf("silence: %.2f LUFS", got[3])
	}
	if got := Levels(nil, rate, 10); len(got) != 0 {
		t.Error(got)
	}
}
