package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/catalog"
	"github.com/ethanpil/teeter-totter/internal/core"
)

func TestFileIsUpToDate(t *testing.T) {
	want, err := build("files.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join("../..", "catalog/supertonic.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Error("catalog/supertonic.json is out of date. Run: go run ./tools/supertoniccatalog")
	}
}

func spec(t *testing.T) *core.ModelSpec {
	t.Helper()
	b, err := build("files.json")
	if err != nil {
		t.Fatal(err)
	}
	s := &core.ModelSpec{}
	if err := json.Unmarshal(b, s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSpecIsValid(t *testing.T) {
	if err := catalog.Validate(spec(t)); err != nil {
		t.Error(err)
	}
}

func TestVersions(t *testing.T) {
	s := spec(t)
	for _, version := range []string{full, small} {
		var names []string
		for _, f := range s.Needed(core.Choice{Variant: version, Language: "fr", Voice: "F2"}) {
			names = append(names, f.Path)
		}
		for _, want := range []string{"LICENSE", "duration_predictor.onnx", "text_encoder.onnx", "unicode_indexer.json", version + "/vector_estimator.onnx", version + "/vocoder.onnx"} {
			if !slices.Contains(names, want) {
				t.Errorf("%s: %s is missing from %q", version, want, names)
			}
		}
	}
}

func TestFileOfUnknownVoice(t *testing.T) {
	s := describe()
	if err := addFiles(&s, lists{Official: repository{Files: []file{{Path: "voice_styles/X1.json"}}}}); err == nil {
		t.Error("no error")
	}
}

func TestCharacterTable(t *testing.T) {
	numbers := slices.Repeat([]string{"-1"}, 1<<16)
	numbers[9], numbers[65535] = "0", "1"
	table, err := characterTable([]byte("[" + strings.Join(numbers, ",") + "]"))
	if err != nil || len(table) != 8192 || table[1] != 2 || table[8191] != 128 {
		t.Errorf("got %d bytes, %v", len(table), err)
	}
	for _, bad := range []string{"", "{}", "[1, 2]"} {
		if _, err := characterTable([]byte(bad)); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}
