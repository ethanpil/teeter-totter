package arabic

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/ort"
)

// golden is what piper1-gpl 1.9.2 gives.
type golden struct {
	Text         string
	Chars, Hints []int64
	Output       string
}

func readGolden(t *testing.T) []golden {
	t.Helper()
	b, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []golden
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func TestSplit(t *testing.T) {
	for _, g := range readGolden(t) {
		in := split(g.Text)
		if !reflect.DeepEqual(in.chars, g.Chars) || !reflect.DeepEqual(in.hints, g.Hints) {
			t.Errorf("%s: got %v %v, want %v %v", g.Text, in.chars, in.hints, g.Chars, g.Hints)
		}
	}
}

func TestJoin(t *testing.T) {
	const fatha, kasra, fathaShadda = 5, 7, 11
	tests := []struct {
		text  string
		marks []uint8
		want  string
	}{
		{"بت", []uint8{fatha, fathaShadda}, "ب\u064Eت\u0651\u064E"},
		{"ب\u0650ت", []uint8{fatha, fatha}, "ب\u0650ت\u064E"},     // typed marks win
		{"ب\u064E\u0651", []uint8{kasra}, "ب\u0651\u064E"},        // in either order
		{"\u064Eب", []uint8{kasra}, "ب\u0650"},                    // a mark without a letter
		{"بxت", []uint8{fatha, kasra}, "ب\u064Exت\u0650"},         // unknown letters stay
		{"ب\u064B\u064C\u064Dت", []uint8{kasra, 200}, "ب\u0650ت"}, // nonsense from either side
		{"_٣ 4", []uint8{noMark, noMark, noMark}, "_٣ 4"},         // digits stay
		{"x\u064Eب", []uint8{kasra}, "xب\u0650"},                  // mark on an unknown letter
	}
	for _, tt := range tests {
		if got := split(tt.text).join(tt.marks); got != tt.want {
			t.Errorf("%q: got %q, want %q", tt.text, got, tt.want)
		}
	}
}

// TestAdd needs a copy of src/piper_tts/tashkeel/model.onnx from piper1-gpl.
func TestAdd(t *testing.T) {
	path := filepath.Join(os.Getenv("TT_MODELS"), "OHF-Voice/piper1-gpl/src/piper_tts/tashkeel/model.onnx")
	if _, err := os.Stat(path); os.Getenv("TT_MODELS") == "" || err != nil {
		t.Skip("the libtashkeel model is not in $TT_MODELS")
	}
	if err := ort.Init(""); err != nil {
		t.Fatal(err)
	}
	v, err := Open(t.Context(), path, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	for _, g := range readGolden(t) {
		got, err := v.Add(t.Context(), g.Text)
		if err != nil || got != g.Output {
			t.Errorf("%s: got %q %v, want %q", g.Text, got, err, g.Output)
		}
	}
	if got, err := v.Add(t.Context(), "hello"); got != "hello" || err != nil {
		t.Errorf("no Arabic: got %q %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := v.Add(ctx, "كتب"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: got %v", err)
	}
}
