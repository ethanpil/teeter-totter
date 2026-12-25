package voices

import (
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/sound"
)

// realVoices loads recordings that people made with their own microphones:
// kyutai/tts-voices, voice-donations and others. They are excerpts, so many are
// short and begin or end within a word.
func realVoices(t *testing.T) map[string]sound.Clip {
	t.Helper()
	root := os.Getenv("TT_MODELS")
	if root == "" {
		t.Skip("set TT_MODELS to a folder with recordings")
	}
	out := map[string]sound.Clip{}
	for _, pattern := range []string{"voice-donations/*.wav", "vctk/*.wav", "cml-tts/fr/*.wav"} {
		paths, err := filepath.Glob(filepath.Join(root, "kyutai", "tts-voices", filepath.FromSlash(pattern)))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			c, err := sound.Load(path, MaxLength)
			if err != nil {
				t.Fatal(err)
			}
			out[filepath.Base(path)] = c
		}
	}
	if len(out) == 0 {
		t.Skip("no recordings in ", root)
	}
	return out
}

func kinds(c sound.Clip) []string {
	out := []string{}
	for _, f := range listen(c).findings(false) {
		out = append(out, f.Kind)
	}
	return out
}

// edit returns a changed copy.
func edit(c sound.Clip, change func(i int, v float64) float64) sound.Clip {
	out := sound.Clip{PCM: make([]float32, len(c.PCM)), SampleRate: c.SampleRate}
	for i, v := range c.PCM {
		out.PCM[i] = float32(change(i, float64(v)))
	}
	return out
}

func gain(c sound.Clip, db float64) sound.Clip {
	return edit(c, func(_ int, v float64) float64 { return v * sound.Amplitude(db) })
}

// overdrive makes a recording louder than the sound card can take, and quieter
// again afterwards.
func overdrive(c sound.Clip) sound.Clip {
	loud := sound.Amplitude(9) / float64(sound.Peak(c.PCM))
	return edit(c, func(_ int, v float64) float64 { return 0.7 * max(-1, min(1, v*loud)) })
}

// hiss adds white noise that is so many dB quieter than the voice.
func hiss(c sound.Clip, below float64) sound.Clip {
	random := rand.New(rand.NewPCG(1, 2))
	level := sound.Amplitude(sound.Loudness(c.PCM, c.SampleRate) - below)
	return edit(c, func(_ int, v float64) float64 { return v + level*random.NormFloat64() })
}

// hum adds what a fan or a mains cable sounds like.
func hum(c sound.Clip, below float64) sound.Clip {
	level := math.Sqrt2 * sound.Amplitude(sound.Loudness(c.PCM, c.SampleRate)-below)
	return edit(c, func(i int, v float64) float64 {
		at := 2 * math.Pi * float64(i) / float64(c.SampleRate)
		return v + level*(math.Sin(150*at)+math.Sin(300*at)+math.Sin(450*at))
	})
}

func join(rate int, parts ...[]float32) sound.Clip {
	return sound.Clip{PCM: slices.Concat(parts...), SampleRate: rate}
}

// TestCleanRecordings must find nothing wrong with ordinary recordings.
func TestCleanRecordings(t *testing.T) {
	clean := 0
	for name, c := range realVoices(t) {
		if name == "TESLLA.wav" { // distorted: hundreds of its peaks have the same height
			if got := kinds(c); !slices.Contains(got, "loud") {
				t.Errorf("%s: %v", name, got)
			}
			continue
		}
		found := kinds(c)
		if slices.ContainsFunc(found, func(kind string) bool { return kind != "short" && kind != "cut" }) {
			t.Errorf("%s: %v", name, found)
		}
		if slices.Contains(found, "cut") {
			continue
		}
		clean++
		twice := join(c.SampleRate, c.PCM, c.PCM)
		for what, c := range map[string]sound.Clip{
			"as it is": twice, "10 dB quieter": gain(twice, -10),
			"without the silence around it": forModels(twice, listen(twice), false), "evened out": forModels(twice, listen(twice), true),
		} {
			if found := kinds(c); len(found) > 0 && !(what == "10 dB quieter" && listen(c).loudness < quietVoice) {
				t.Errorf("%s, %s: %v", name, what, found)
			}
		}
	}
	if clean < 10 {
		t.Error("only", clean, "clean recordings")
	}
}

func TestDamagedRecordings(t *testing.T) {
	for name, c := range realVoices(t) {
		if slices.Contains(kinds(c), "cut") || name == "TESLLA.wav" {
			continue
		}
		rate := c.SampleRate
		silence := func(seconds float64) []float32 { return make([]float32, int(seconds*float64(rate))) }
		loudest := slices.Index(c.PCM, slices.Max(c.PCM[rate:len(c.PCM)-rate])) // inside a word
		once := c.PCM
		c = join(rate, once, once)
		for _, d := range []struct {
			what   string
			clip   sound.Clip
			finds  string
			usable bool
		}{
			{"4 seconds", join(rate, c.PCM[:4*rate]), "short", false},
			{"quiet", gain(c, quietVoice-3-listen(c).loudness), "quiet", true},
			{"distorted", overdrive(c), "loud", true},
			{"hiss", hiss(c, 20), "noise", true},
			{"hum", hum(c, 20), "noise", true},
			{"begins in a word", join(rate, c.PCM[loudest:]), "cut", true},
			{"ends in a word", join(rate, c.PCM[:len(once)+loudest+rate/20]), "cut", true},
			{"stop", join(rate, once, silence(4), once), "gaps", true},
			{"mostly silence", join(rate, once[:6*rate], silence(16), once[:6*rate]), "silence", true},
			{"long", join(rate, c.PCM, c.PCM), "long", true},
			{"empty", join(rate, silence(12)), "silence", false},
			{"only hiss", hiss(join(rate, silence(12)), 0), "silence", false},
		} {
			f := listen(d.clip).findings(false)
			if got := kinds(d.clip); !slices.Contains(got, d.finds) || usable(f) != d.usable {
				t.Errorf("%s, %s: %v, usable %v", name, d.what, got, usable(f))
			}
		}
	}
}

// TestEvenedOut checks the loudness of what the models hear.
func TestEvenedOut(t *testing.T) {
	for name, c := range realVoices(t) {
		for _, db := range []float64{-15, 0} {
			c := gain(c, db)
			out := forModels(c, listen(c), true)
			loud, peak := sound.Loudness(out.PCM, out.SampleRate), sound.Decibels(float64(sound.Peak(out.PCM)))
			before := sound.Decibels(float64(sound.Peak(c.PCM)))
			switch {
			case out.SampleRate != 24000 || peak > max(mostPeak, before)+0.1 || loud > evenLevel+0.2:
				t.Errorf("%s %+.0f dB: %.1f LUFS, peak %.1f dBFS", name, db, loud, peak)
			case loud < evenLevel-0.2 && peak < mostPeak-0.1:
				t.Errorf("%s %+.0f dB: only %.1f LUFS, though the peak is at %.1f dBFS", name, db, loud, peak)
			}
		}
	}
}
