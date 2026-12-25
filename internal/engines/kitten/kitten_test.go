package kitten

import (
	"archive/zip"
	"encoding/binary"
	"encoding/json"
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
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/misaki"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/styletts"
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
	Model     string
	Voice     string
	Speed     float64
	InputIDs  []int64 `json:"input_ids"`
	Durations []int64
	Samples   int
	RMS       float64 `json:"rms_approx"`
	Trimmed   int     `json:"after_trim_later"`
}

type golden struct {
	Phonemes string
	Runs     []run
}

func choose(spec *core.ModelSpec, variant, voice string) core.Choice {
	return core.Choice{Variant: variant, Language: spec.Voice(voice).Languages[0], Voice: voice}
}

func TestNumbersAndCut(t *testing.T) {
	g := readJSON[golden](t, "testdata/sound.json")
	for _, r := range g.Runs {
		if ids := frame(misaki.Kitten.IDs(g.Phonemes)); !slices.Equal(ids, r.InputIDs) {
			t.Errorf("got %v, want %v", ids, r.InputIDs)
		}
		if got := len(cut(styletts.Sound{PCM: make([]float32, r.Samples), Durations: r.Durations})); got != r.Trimmed {
			t.Errorf("%s at speed %v: %d samples after the cut, want %d", r.Model, r.Speed, got, r.Trimmed)
		}
	}
}

func TestCutKeepsStrangeSound(t *testing.T) {
	pcm := make([]float32, 1200)
	for _, durations := range [][]int64{nil, {0, 0}, {2}, {1, 1}} {
		if got := cut(styletts.Sound{PCM: pcm, Durations: durations}); len(got) != len(pcm) {
			t.Errorf("%v: %d samples left", durations, len(got))
		}
	}
}

// TestSound compares with what onnxruntime gives in Python for the same
// phonemes. The model adds a little noise, so single samples differ.
func TestSound(t *testing.T) {
	spec := enginetest.Spec(t, "kitten")
	g := readJSON[golden](t, "testdata/sound.json")
	for _, r := range g.Runs {
		t.Run(r.Model, func(t *testing.T) {
			variant := "standard"
			if strings.HasSuffix(r.Model, "int4") {
				variant = "small"
			}
			choice := choose(spec, variant, r.Voice)
			e := enginetest.Load(t, spec, choice)
			in := enginetest.Input(spec, choice, "")
			in.Spans = []core.Span{{IPA: g.Phonemes, Word: "test"}}
			in.Settings["speed"] = r.Speed
			trimmed, _ := enginetest.Speak(t, e, in)
			if len(trimmed) != r.Trimmed {
				t.Errorf("%d samples after the cut, want %d", len(trimmed), r.Trimmed)
			}
			in.KeepSilence = true
			pcm, trace := enginetest.Speak(t, e, in)
			if len(pcm) != r.Samples || trace.Tokens != len(r.InputIDs) {
				t.Errorf("%d samples for %d numbers, want %d for %d", len(pcm), trace.Tokens, r.Samples, len(r.InputIDs))
			}
			if got := rms(pcm); math.Abs(got/r.RMS-1) > 0.1 {
				t.Errorf("rms %v, want about %v", got, r.RMS)
			}
		})
	}
}

func rms(pcm []float32) float64 {
	sum := 0.0
	for _, x := range pcm {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum / float64(len(pcm)))
}

// TestVoicesMatchFiles checks that the description names exactly the voices that
// the files hold.
func TestVoicesMatchFiles(t *testing.T) {
	spec := enginetest.Spec(t, "kitten")
	for _, l := range spec.Languages {
		want := voicesOf(spec, l.Code)
		file, err := enginekit.OnlyFile(enginetest.Options(t, spec, choose(spec, "standard", want[0])), "*.npz")
		if err != nil {
			t.Fatal(err)
		}
		voices, err := readVoices(file)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for id := range voices {
			got = append(got, id)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", l.Code, got, want)
		}
	}
}

func TestSpeech(t *testing.T) {
	spec := enginetest.Spec(t, "kitten")
	most := map[string]float64{"en-US": 0.05, "hi-IN": 0.4, "ru-RU": 0.12} // share of wrong words
	for _, variant := range spec.Variants {
		for _, l := range spec.Languages {
			t.Run(variant.ID+"/"+l.Code, func(t *testing.T) {
				voices := voicesOf(spec, l.Code)
				limit := most[l.Code]
				if limit == 0 {
					limit = 0.08
				}
				speechtest.Check(t, spec, choose(spec, variant.ID, voices[0]), voices, limit)
			})
		}
	}
}

func voicesOf(spec *core.ModelSpec, language string) []string {
	var out []string
	for _, v := range spec.Voices {
		if v.Languages[0] == language {
			out = append(out, v.ID)
		}
	}
	return out
}

func TestStops(t *testing.T) {
	spec := enginetest.Spec(t, "kitten")
	choice := choose(spec, "standard", "grace")
	text := strings.Repeat("The train was late again and she bought a coffee. ", 30)
	enginetest.Stops(t, enginetest.Load(t, spec, choice), enginetest.Input(spec, choice, text))
}

func TestWrongRequests(t *testing.T) {
	spec := enginetest.Spec(t, "kitten")
	choice := choose(spec, "standard", "grace")
	e := enginetest.Load(t, spec, choice)
	nothing := func([]float32) error { t.Error("made a sound"); return nil }

	in := enginetest.Input(spec, choice, "Hello.")
	in.Voice = "gone"
	var forPeople *core.UserError
	if _, err := e.Speak(t.Context(), in, nothing); !errors.As(err, &forPeople) {
		t.Errorf("unknown voice: got %v", err)
	}
	in = enginetest.Input(spec, choice, "Hallo.")
	in.Language = "de-DE"
	if _, err := e.Speak(t.Context(), in, nothing); err == nil {
		t.Error("a language that is not loaded: no error")
	}
}

func npy(header string, data []byte) []byte {
	b := append([]byte("\x93NUMPY\x01\x00"), 0, 0)
	binary.LittleEndian.PutUint16(b[8:], uint16(len(header)))
	return append(append(b, header...), data...)
}

const goodHeader = "{'descr': '<f4', 'fortran_order': False, 'shape': (1, 256), }\n"

func TestReadVoices(t *testing.T) {
	row := make([]byte, 1024)
	good := npy(goodHeader, row)
	write := func(content []byte) string {
		path := filepath.Join(t.TempDir(), "voices é.npz")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		w, err := z.Create("anna.npy")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(z.Close(), f.Close()); err != nil {
			t.Fatal(err)
		}
		return path
	}
	voices, err := readVoices(write(good))
	if err != nil || len(voices) != 1 || len(voices["anna"]) != 256 {
		t.Fatalf("got %d voices, %v", len(voices), err)
	}
	for name, bad := range map[string][]byte{
		"empty":        nil,
		"cut header":   good[:30],
		"cut data":     good[:len(good)-1],
		"other format": npy(strings.Replace(goodHeader, "<f4", "<f8", 1), row),
		"other order":  npy(strings.Replace(goodHeader, "False", "True", 1), row),
		"too large":    npy(goodHeader, make([]byte, maxVoiceBytes)),
	} {
		if _, err := readVoices(write(bad)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	junk := filepath.Join(t.TempDir(), "junk")
	if err := os.WriteFile(junk, good, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{junk, junk + "-missing"} {
		if _, err := readVoices(path); err == nil {
			t.Errorf("%s: no error", path)
		}
	}
}
