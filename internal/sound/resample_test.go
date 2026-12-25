package sound

import (
	"fmt"
	"math"
	"testing"
)

// snr compares the middle of pcm with the ideal tone, in dB.
func snr(pcm []float32, freq float64, rate int, amplitude float64) float64 {
	var signal, noise float64
	for i := len(pcm) / 10; i < len(pcm)*9/10; i++ {
		want := amplitude * math.Sin(2*math.Pi*freq*float64(i)/float64(rate))
		signal += want * want
		noise += (float64(pcm[i]) - want) * (float64(pcm[i]) - want)
	}
	return 10 * math.Log10(signal/noise)
}

func TestResample(t *testing.T) {
	for _, r := range [][2]int{
		{48000, 24000}, {44100, 24000}, {48000, 16000}, {44100, 22050}, {8000, 24000},
		{22050, 24000}, {24000, 48000}, {24000, 44100}, {44100, 48000}, {96000, 24000}, {22050, 16000},
	} {
		from, to := r[0], r[1]
		t.Run(fmt.Sprintf("%d_%d", from, to), func(t *testing.T) {
			band := float64(min(from, to)) / 2
			worst := math.Inf(1)
			for _, part := range []float64{0.01, 0.3, 0.7, 0.85} {
				got := Resample(tone(band*part, from, from, 0.5), from, to)
				if len(got) != to {
					t.Fatalf("%d samples for one second", len(got))
				}
				worst = min(worst, snr(got, band*part, to, 0.5)) // also proves zero delay
			}
			if worst < 85 {
				t.Errorf("SNR %.1f dB", worst)
			}
			if to >= from {
				t.Logf("SNR %.1f dB", worst)
				return
			}
			// A tone above the new limit must disappear instead of folding back.
			got := Resample(tone(band*1.02, from, from, 0.5), from, to)
			rest := Decibels(RMS(got[to/10:to*9/10]) / (0.5 / math.Sqrt2))
			if rest > -85 {
				t.Errorf("alias at %.1f dB", rest)
			}
			t.Logf("SNR %.1f dB, alias %.1f dB", worst, rest)
		})
	}
}

func TestResampleEdges(t *testing.T) {
	if got := Resample(nil, 48000, 24000); len(got) != 0 {
		t.Error("made sound from nothing")
	}
	if got := Resample([]float32{0.5}, 8000, 24000); len(got) != 3 {
		t.Error("one sample:", got)
	}
	// 2^31 is passed inside the position after 90 s; precision must not suffer.
	const from, to = 44100, 48000
	pcm := tone(1000, from, from*100, 0.5)
	got := Resample(pcm[from*98:], from, to)
	if s := snr(got, 1000, to, 0.5); s < 85 {
		t.Errorf("SNR %.1f dB", s)
	}
}

func BenchmarkResample(b *testing.B) {
	pcm := tone(440, 44100, 441000, 0.5)
	for b.Loop() {
		Resample(pcm, 44100, 24000)
	}
}
