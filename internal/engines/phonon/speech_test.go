package phonon

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
)

const sentence = "The old lighthouse keeper walked slowly down to the harbor and waited for the evening train."

func rms(pcm []float32) float64 {
	sum := 0.0
	for _, x := range pcm {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum / float64(max(1, len(pcm))))
}

func choice(variant string) core.Choice {
	return core.Choice{Variant: variant, Language: "en", Voice: "marlowe"}
}

// TestSound compares with the reference in Python at temperature 0, where
// nothing is random. Models differ a little between processors.
func TestSound(t *testing.T) {
	spec := enginetest.Spec(t, "phonon")
	for variant, want := range map[string]struct {
		rms    float64
		frames []float64 // the loudness of each frame, without the silence at the end
	}{
		"full":    {0.05992, []float64{0.0008, 0.0057, 0.0812, 0.1181, 0.1325, 0.0996, 0.0437, 0.1062, 0.0367, 0.1106, 0.0694, 0.0407, 0.0294, 0.0201}},
		"compact": {0.0571, []float64{0.0009, 0.0054, 0.0767, 0.1144, 0.1231, 0.0938, 0.0248, 0.0986, 0.0397, 0.1119, 0.0674, 0.0415, 0.0309, 0.019}},
	} {
		t.Run(variant, func(t *testing.T) {
			e := enginetest.Load(t, spec, choice(variant))
			in := enginetest.Input(spec, choice(variant), "Hello from Phonon.")
			in.Settings["temperature"] = 0
			in.Settings["fade_in"] = 0
			pcm, trace := enginetest.Speak(t, e, in)
			if trace.Sent != "Hello from Phonon." || trace.Tokens != 7 || len(trace.Notes) > 0 {
				t.Errorf("trace %+v", trace)
			}
			if len(pcm) != 44160 || math.Abs(rms(pcm)-want.rms) > 0.004 {
				t.Fatalf("%d samples with rms %.5f, want 44160 with %.5f", len(pcm), rms(pcm), want.rms)
			}
			for i, w := range want.frames {
				if got := rms(pcm[i*frameSamples : (i+1)*frameSamples]); math.Abs(got-w) > 0.02 {
					t.Errorf("frame %d: rms %.4f, want %.4f", i, got, w)
				}
			}
		})
	}
}

func TestSpeech(t *testing.T) {
	spec := enginetest.Spec(t, "phonon")
	texts := []struct{ write, hear string }{
		{sentence, sentence},
		{"That was a damn good fucking joke, you lucky bastard. Holy shit, I laughed my ass off.", "That was a damn good fucking joke, you lucky bastard. Holy shit, I laughed my ass off."},
		{"On 2024-03-15 the ticket cost $4.59.", "On the 15th of March 2024, the ticket cost $4.59."},
	}
	for _, v := range spec.Variants {
		t.Run(v.ID, func(t *testing.T) {
			e := enginetest.Load(t, spec, choice(v.ID))
			var pcm []float32
			var reference []string
			for _, s := range texts {
				p, trace := enginetest.Speak(t, e, enginetest.Input(spec, choice(v.ID), s.write))
				if len(trace.Notes) > 0 {
					t.Error(trace.Notes)
				}
				pcm = append(append(pcm, p...), make([]float32, sampleRate/2)...)
				reference = append(reference, s.hear)
			}
			if wrong := enginetest.WordErrors(t, pcm, sampleRate, strings.Join(reference, " "), "en"); wrong > 0.2 {
				t.Errorf("%.0f%% of the words are wrong", wrong*100)
			}
		})
	}
}

// TestMixSaysAll has mixes speak very short sentences. The last one used to go
// missing in most tries.
func TestMixSaysAll(t *testing.T) {
	spec := enginetest.Spec(t, "phonon")
	e := enginetest.Load(t, spec, choice("full"))
	missing := 0
	for _, mix := range [][]core.VoiceMix{
		{{Voice: "marlowe", Weight: 1}, {Voice: "harper", Weight: 1}},
		{{Voice: "marlowe", Weight: 1}, {Voice: "grub-the-ogre", Weight: 1}, {Voice: "zoey", Weight: 1}},
	} {
		for seed := range int64(4) {
			in := enginetest.Input(spec, choice("full"), "One. Two. Three.")
			in.Blend, in.Seed = mix, seed+1
			pcm, _ := enginetest.Speak(t, e, in)
			// What is heard may be written in words or in digits.
			if enginetest.WordErrors(t, pcm, sampleRate, "one two three", "en") > 0 && enginetest.WordErrors(t, pcm, sampleRate, "1 2 3", "en") > 0 {
				missing++
			}
		}
	}
	if missing > 1 {
		t.Errorf("a word was missing or wrong in %d of 8 tries", missing)
	}
}

func TestStops(t *testing.T) {
	spec := enginetest.Spec(t, "phonon")
	enginetest.Stops(t, enginetest.Load(t, spec, choice("full")), enginetest.Input(spec, choice("full"), strings.Repeat(sentence+" ", 8)))
}

func TestSettings(t *testing.T) {
	spec := enginetest.Spec(t, "phonon")
	c := choice("compact")
	e := enginetest.Load(t, spec, c)
	speak := func(change func(*core.Input)) ([]float32, core.Trace) {
		in := enginetest.Input(spec, c, sentence)
		in.Seed = 7
		change(&in)
		return enginetest.Speak(t, e, in)
	}
	set := func(id string, v float64) func(*core.Input) { return func(in *core.Input) { in.Settings[id] = v } }
	usual, trace := speak(func(*core.Input) {})
	if len(trace.Notes) > 0 {
		t.Error(trace.Notes)
	}
	if again, _ := speak(func(*core.Input) {}); !slices.Equal(usual, again) {
		t.Error("the same seed gave another sound")
	}
	if other, _ := speak(func(in *core.Input) { in.Seed = 8 }); slices.Equal(usual, other) {
		t.Error("another seed gave the same sound")
	}
	for id, v := range map[string]float64{"noise_limit": 0.5, "temperature": 0.5} {
		if other, _ := speak(set(id, v)); slices.Equal(usual, other) {
			t.Errorf("%s makes no difference", id)
		}
	}
	slow, _ := speak(set("speed", 0.85))
	fast, _ := speak(set("speed", 1.35))
	if len(slow) <= len(usual) || len(fast) >= len(usual) {
		t.Errorf("%d samples when slow, %d usually, %d when fast", len(slow), len(usual), len(fast))
	}
	short, _ := speak(set("tail", 0))
	long, _ := speak(set("tail", 10))
	if len(long)-len(short) != 10*frameSamples {
		t.Errorf("%d and %d samples, want 10 frames of difference", len(short), len(long))
	}
	hard, _ := speak(set("fade_in", 0))
	if hard[60] == usual[60] || hard[500] != usual[500] {
		t.Error("the soft start does not work")
	}
	mixed, _ := speak(func(in *core.Input) {
		in.Blend = []core.VoiceMix{{Voice: "marlowe", Weight: 1}, {Voice: "reuben", Weight: 1}}
	})
	if slices.Equal(mixed, usual) {
		t.Error("a mix sounds like one voice")
	}
	alone, _ := speak(func(in *core.Input) {
		in.Blend = []core.VoiceMix{{Voice: "marlowe", Weight: 2}, {Voice: "reuben", Weight: 0}}
	})
	if !slices.Equal(alone, usual) {
		t.Error("a mix of one voice differs from it")
	}
	// Too little time stands for a model that never ends.
	stopped, trace := speak(set("length_limit", 0.2))
	if !trace.Incomplete || len(trace.Notes) != 1 || !strings.Contains(trace.Notes[0], "did not find the end") || len(stopped) >= len(usual) {
		t.Errorf("%d samples, %q", len(stopped), trace.Notes)
	}
	nothing, trace := speak(func(in *core.Input) { in.Spans = []core.Span{{Text: "?! …"}} })
	if len(nothing) > 0 || len(trace.Notes) != 1 {
		t.Errorf("%d samples, %q", len(nothing), trace.Notes)
	}
}

func TestWrongRequests(t *testing.T) {
	spec := enginetest.Spec(t, "phonon")
	e := enginetest.Load(t, spec, choice("compact"))
	nothing := func([]float32) error { t.Error("made a sound"); return nil }
	for name, change := range map[string]func(*core.Input){
		"unknown voice":    func(in *core.Input) { in.Voice = "gone" },
		"no share":         func(in *core.Input) { in.Blend = []core.VoiceMix{{Voice: "marlowe"}} },
		"unknown in a mix": func(in *core.Input) { in.Blend = []core.VoiceMix{{Voice: "gone", Weight: 1}} },
	} {
		in := enginetest.Input(spec, choice("compact"), "Hello.")
		change(&in)
		var forPeople *core.UserError
		if _, err := e.Speak(t.Context(), in, nothing); !errors.As(err, &forPeople) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestVoiceFiles(t *testing.T) {
	spec := enginetest.Spec(t, "phonon")
	all := enginekit.Voices{Options: enginetest.Options(t, spec, choice("compact")), Extension: ".bin", Parse: parseVoice}
	for _, v := range spec.Voices {
		if _, err := all.Of(core.Input{Voice: v.ID}); err != nil {
			t.Error(err)
		}
	}
}

// TestDamagedFiles checks that a bad file is reported and nothing is left open.
func TestDamagedFiles(t *testing.T) {
	spec := enginetest.Spec(t, "phonon")
	find := enginetest.Options(t, spec, choice("compact")).File
	bad := filepath.Join(t.TempDir(), "damaged")
	if err := os.WriteFile(bad, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	otherNetwork, err := find(soundFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, file string }{
		{tokenizerFile, bad}, {speechCompact, bad}, {soundFile, bad},
		{speechCompact, otherNetwork}, {speechCompact, filepath.Join(t.TempDir(), "gone")},
	} {
		o := enginetest.Options(t, spec, choice("compact"))
		o.File = func(path string) (string, error) {
			if path == c.name {
				return c.file, nil
			}
			return find(path)
		}
		if e, err := open(t.Context(), o); err == nil {
			t.Errorf("%s in place of %s: no error", c.file, c.name)
			_ = e.Close()
		}
	}
}
