package enginekit

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func TestVoices(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"a.bin": "\x00\x00\x80\x3f", "b.bin": "\x00\x00\x40\x40", "bad.bin": "x"} { // 1, 3
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reads := 0
	v := Voices{Extension: ".bin", Parse: Floats, Options: core.LoadOptions{
		Spec: &core.ModelSpec{Name: "Test", Voices: []core.Voice{{ID: "a"}, {ID: "b"}, {ID: "bad"}}},
		File: func(path string) (string, error) { reads++; return filepath.Join(dir, filepath.Base(path)), nil },
	}}
	mix := func(voice string, weight float64) core.Input {
		return core.Input{Blend: []core.VoiceMix{{Voice: "a", Weight: 1}, {Voice: voice, Weight: weight}}}
	}
	for _, c := range []struct {
		in   core.Input
		want float32
	}{{core.Input{Voice: "a"}, 1}, {core.Input{Voice: "b"}, 3}, {mix("b", 1), 2}, {mix("b", 3), 2.5}, {mix("b", 0), 1}} {
		if got, err := v.Of(c.in); err != nil || !slices.Equal(got, []float32{c.want}) {
			t.Errorf("%+v: got %v, %v", c.in, got, err)
		}
	}
	if reads != 2 {
		t.Errorf("%d files were read, want 2", reads)
	}
	var forPeople *core.UserError
	for _, in := range []core.Input{{Voice: "gone"}, mix("gone", 1), mix("b", -1), {Blend: []core.VoiceMix{{Voice: "a"}}}} {
		if _, err := v.Of(in); !errors.As(err, &forPeople) {
			t.Errorf("%+v: got %v", in, err)
		}
	}
	if _, err := v.Of(core.Input{Voice: "bad"}); err == nil {
		t.Error("damaged file: no error")
	}
	v.Finish = func(mix []float32, voices [][]float32, shares []float64) {
		if !slices.Equal(mix, []float32{2.5}) || len(voices) != 2 || !slices.Equal(shares, []float64{0.25, 0.75}) {
			t.Errorf("a mix is finished with %v, %v, %v", mix, voices, shares)
		}
		mix[0] = 7
	}
	if got, err := v.Of(mix("b", 3)); err != nil || got[0] != 7 {
		t.Errorf("a finished mix: %v, %v", got, err)
	}
	if got, err := v.Of(core.Input{Voice: "b"}); err != nil || got[0] != 3 {
		t.Errorf("one voice after a mix: %v, %v", got, err)
	}
}

func TestMix(t *testing.T) {
	a, b := []float32{0, 1}, []float32{4, 5}
	if mix, err := Mix([][]float32{a, b}, []float64{3, 1}); err != nil || !slices.Equal(mix, []float32{1, 2}) {
		t.Errorf("got %v, %v", mix, err)
	}
	if a[0] != 0 || b[0] != 4 {
		t.Error("the voices were changed")
	}
	for name, c := range map[string]struct {
		voices  [][]float32
		weights []float64
	}{
		"nothing":     {nil, nil},
		"counts":      {[][]float32{a, b}, []float64{1}},
		"all zero":    {[][]float32{a, b}, []float64{0, 0}},
		"negative":    {[][]float32{a, b}, []float64{2, -1}},
		"NaN":         {[][]float32{a, b}, []float64{1, math.NaN()}},
		"infinite":    {[][]float32{a, b}, []float64{1, math.Inf(1)}},
		"other sizes": {[][]float32{a, {1}}, []float64{1, 1}},
	} {
		if _, err := Mix(c.voices, c.weights); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestFloats(t *testing.T) {
	if got, err := Floats([]byte{0, 0, 0x80, 0x3f, 0, 0, 0, 0xc0}); err != nil || !slices.Equal(got, []float32{1, -2}) {
		t.Errorf("got %v, %v", got, err)
	}
	for name, b := range map[string][]byte{"cut": {0, 0, 0}, "infinite": {0, 0, 0x80, 0x7f}, "not a number": {0, 0, 0xc0, 0x7f}} {
		if _, err := Floats(b); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestOnlyFile(t *testing.T) {
	spec := &core.ModelSpec{ID: "x", Files: []core.File{
		{Path: "onnx/a.onnx", Languages: []string{"fr"}}, {Path: "onnx/b.onnx", Languages: []string{"de"}},
		{Path: "onnx/b.onnx.data"}, {Path: "c1.bin"}, {Path: "c2.bin"},
	}}
	o := core.LoadOptions{Spec: spec, Choice: core.Choice{Language: "de"}, File: func(p string) (string, error) { return "/m/" + p, nil }}
	for pattern, want := range map[string]string{"*.onnx": "/m/onnx/b.onnx", "c1.bin": "/m/c1.bin", "*.bin": "", "a.onnx": "", "[": ""} {
		if got, err := OnlyFile(o, pattern); got != want || (err == nil) != (want != "") {
			t.Errorf("%s: got %q, %v", pattern, got, err)
		}
	}
}

func TestNoise(t *testing.T) {
	for _, c := range []struct{ temperature, limit, spread float64 }{
		{0, 0, 0}, {0.25, 0, 0.5}, {1, 0, 1}, {1, 3, 0.985}, {1, 0.001, 0},
	} {
		frame, again := make([]float32, 100_000), make([]float32, 100_000)
		NewNoise(1, c.temperature, c.limit).Fill(frame)
		NewNoise(1, c.temperature, c.limit).Fill(again)
		if !slices.Equal(frame, again) {
			t.Errorf("%+v: the same seed gives other noise", c)
		}
		sum := 0.0
		for _, v := range frame {
			sum += float64(v) * float64(v)
			if c.limit > 0 && math.Abs(float64(v)) > c.limit {
				t.Fatalf("%+v: got %v", c, v)
			}
		}
		if got := math.Sqrt(sum / float64(len(frame))); math.Abs(got-c.spread) > 0.01 {
			t.Errorf("%+v: spread %v", c, got)
		}
	}
}

func TestSplit(t *testing.T) {
	var p Pieces[float64]
	for i, piece := range []struct {
		text  string
		score float64
	}{{"a", -1}, {"b", -1}, {"ab", -2}, {"é", -1}, {"éa", -1.5}, {"abab", -5}} {
		p.Add(piece.text, i, piece.score)
	}
	for text, want := range map[string][]Piece{
		"":     nil,
		"ab":   {{2, "ab"}}, // as good as "a" and "b", and found first
		"aéa":  {{0, "a"}, {4, "éa"}},
		"b声a":  {{1, "b"}, {-1, "声"}, {0, "a"}},
		"abab": {{2, "ab"}, {2, "ab"}},
	} {
		if got := p.Split(text); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
	}
	if p.Len() != 6 || !p.Has("ab") || p.Has("c") {
		t.Error("the pieces are not known")
	}
}
