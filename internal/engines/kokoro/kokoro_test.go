package kokoro

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/misaki"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/styletts/speechtest"
)

func readJSON[T any](t *testing.T, file string) (v T) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

type run struct {
	Variant     string
	Voice       string
	Speed       float64
	InputIDs    []int64 `json:"input_ids"`
	StyleRow    int     `json:"style_row"`
	Samples     int
	RMS, Peak   float64
	SaidSamples int `json:"said_samples"`
}

type golden struct {
	Phonemes string
	Runs     []run
}

func choose(variant, language, voice string) core.Choice {
	return core.Choice{Variant: variant, Language: language, Voice: voice}
}

func TestNumbers(t *testing.T) {
	g := readJSON[golden](t, "testdata/sound.json")
	for _, r := range g.Runs {
		ids := frame(misaki.Kokoro.IDs(g.Phonemes))
		if !slices.Equal(ids, r.InputIDs) {
			t.Errorf("got %v, want %v", ids, r.InputIDs)
		}
		if got := row(len(ids)); got != r.StyleRow {
			t.Errorf("row %d, want %d", got, r.StyleRow)
		}
	}
}

// blend reads "a:0.6,b:0.4". The weights are doubled, because only their ratio
// may matter.
func blend(t *testing.T, voices string) []core.VoiceMix {
	t.Helper()
	var out []core.VoiceMix
	for part := range strings.SplitSeq(voices, ",") {
		id, weight, found := strings.Cut(part, ":")
		if !found {
			return nil
		}
		var w float64
		if err := json.Unmarshal([]byte(weight), &w); err != nil {
			t.Fatal(err)
		}
		out = append(out, core.VoiceMix{Voice: id, Weight: 2 * w})
	}
	return out
}

// TestSound compares with what onnxruntime gives in Python for the same phonemes.
func TestSound(t *testing.T) {
	spec := enginetest.Spec(t, "kokoro")
	g := readJSON[golden](t, "testdata/sound.json")
	for _, r := range g.Runs {
		t.Run(r.Variant+"/"+r.Voice, func(t *testing.T) {
			choice := choose(r.Variant, "en-US", "af_heart")
			e := enginetest.Load(t, spec, choice)
			in := enginetest.Input(spec, choice, "")
			in.Spans = []core.Span{{IPA: g.Phonemes, Word: "test"}}
			in.Settings["speed"] = r.Speed
			in.Blend = blend(t, r.Voice)
			in.KeepSilence = true
			pcm, trace := enginetest.Speak(t, e, in)
			if trace.Phonemes != g.Phonemes || trace.Tokens != len(r.InputIDs) {
				t.Fatalf("unexpected trace %+v", trace)
			}
			if len(pcm) != r.Samples {
				t.Fatalf("%d samples, want %d", len(pcm), r.Samples)
			}
			if rms, peak := measure(pcm); math.Abs(rms/r.RMS-1) > 0.02 || math.Abs(peak/r.Peak-1) > 0.02 {
				t.Errorf("rms %v and peak %v, want %v and %v", rms, peak, r.RMS, r.Peak)
			}
			in.KeepSilence = false
			if trimmed, _ := enginetest.Speak(t, e, in); len(trimmed) < r.SaidSamples-5 || len(trimmed) > r.SaidSamples+5 {
				t.Errorf("%d samples after trimming, want about %d", len(trimmed), r.SaidSamples)
			}
		})
	}
}

func measure(pcm []float32) (rms, peak float64) {
	for _, x := range pcm {
		rms += float64(x) * float64(x)
		peak = max(peak, math.Abs(float64(x)))
	}
	return math.Sqrt(rms / float64(len(pcm))), peak
}

func TestVoicesAreInFiles(t *testing.T) {
	spec := enginetest.Spec(t, "kokoro")
	needed := spec.Needed(choose("full", "fr-FR", "ff_siwis"))
	for _, v := range spec.Voices {
		if !slices.ContainsFunc(needed, func(f core.File) bool { return f.Path == "voices/"+v.ID+".bin" }) {
			t.Errorf("%s is not downloaded with every choice, so it could not be mixed", v.ID)
		}
	}
}

func TestSpeech(t *testing.T) {
	spec := enginetest.Spec(t, "kokoro")
	for _, tt := range []struct {
		voice string
		most  float64 // share of wrong words
	}{
		{"af_heart", 0.05}, {"bf_emma", 0.05}, {"ef_dora", 0.05}, {"ff_siwis", 0.08}, {"if_sara", 0.08}, {"pf_dora", 0.05}, {"hf_alpha", 0.4},
	} {
		t.Run(tt.voice, func(t *testing.T) {
			choice := choose("full", spec.Voice(tt.voice).Languages[0], tt.voice)
			speechtest.Check(t, spec, choice, []string{tt.voice}, tt.most)
		})
	}
}

func TestVariants(t *testing.T) {
	const text = "The museum opens at nine, but the special exhibition does not start until noon."
	spec := enginetest.Spec(t, "kokoro")
	for _, v := range spec.Variants {
		t.Run(v.ID, func(t *testing.T) {
			choice := choose(v.ID, "en-US", "af_bella")
			pcm, _ := enginetest.Speak(t, enginetest.Load(t, spec, choice), enginetest.Input(spec, choice, text))
			if wrong := enginetest.WordErrors(t, pcm, 24000, text, "en"); wrong > 0.1 {
				t.Errorf("%.0f%% of the words are wrong", wrong*100)
			}
		})
	}
}

func TestStops(t *testing.T) {
	spec := enginetest.Spec(t, "kokoro")
	choice := choose("full", "en-US", "af_heart")
	text := strings.Repeat("The train was late again and she bought a coffee. ", 8)
	enginetest.Stops(t, enginetest.Load(t, spec, choice), enginetest.Input(spec, choice, text))
}

func TestRequests(t *testing.T) {
	spec := enginetest.Spec(t, "kokoro")
	choice := choose("full", "en-US", "af_heart")
	e := enginetest.Load(t, spec, choice)
	speak := func(change func(*core.Input)) ([]float32, core.Trace, error) {
		in := enginetest.Input(spec, choice, "Hello there. How are you?")
		change(&in)
		var pcm []float32
		trace, err := e.Speak(t.Context(), in, func(p []float32) error { pcm = append(pcm, p...); return nil })
		return pcm, trace, err
	}
	for name, change := range map[string]func(*core.Input){
		"voice":        func(in *core.Input) { in.Voice = "gone" },
		"path":         func(in *core.Input) { in.Voice = "../voices/af_heart" },
		"language":     func(in *core.Input) { in.Language = "ja-JP" },
		"mixed voice":  func(in *core.Input) { in.Blend = []core.VoiceMix{{Voice: "gone", Weight: 1}} },
		"mixed weight": func(in *core.Input) { in.Blend = []core.VoiceMix{{Voice: "af_heart"}} },
	} {
		pcm, _, err := speak(change)
		var forPeople *core.UserError
		if !errors.As(err, &forPeople) || len(pcm) > 0 {
			t.Errorf("wrong %s: got %v and %d samples", name, err, len(pcm))
		}
	}
	if pcm, trace, err := speak(func(in *core.Input) { in.Spans = []core.Span{{Text: " ... "}} }); err != nil || len(pcm) > 0 || len(trace.Notes) == 0 {
		t.Errorf("nothing to say: %d samples, %+v, %v", len(pcm), trace, err)
	}
	// A voice of another language keeps its sound and speaks the language asked for.
	if pcm, _, err := speak(func(in *core.Input) { in.Voice = "ff_siwis" }); err != nil || len(pcm) < 24000 {
		t.Errorf("French voice in English: %d samples, %v", len(pcm), err)
	}
	long := func(limit, gap float64) (int, core.Trace) {
		pcm, trace, err := speak(func(in *core.Input) {
			in.Spans = []core.Span{{Text: strings.Repeat("Hello there, my friend. ", 6)}}
			in.Settings["part_length"], in.Gap = limit, gap
		})
		if err != nil {
			t.Fatal(err)
		}
		return len(pcm), trace
	}
	_, one := long(510, 0)
	without, many := long(50, 0)
	cuts := strings.Count(many.Phonemes, "\n")
	if strings.Contains(one.Phonemes, "\n") || cuts < 2 {
		t.Errorf("parts: got %q and %q", one.Phonemes, many.Phonemes)
	}
	if with, _ := long(50, 0.5); with != without+cuts*12000 {
		t.Errorf("%d cuts with half a second each: %d samples, and %d without", cuts, with, without)
	}
}
