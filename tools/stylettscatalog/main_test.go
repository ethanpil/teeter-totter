package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func TestFilesAreUpToDate(t *testing.T) {
	outputs, err := build("files.json")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range outputs {
		got, err := os.ReadFile(filepath.Join("../..", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
			t.Errorf("%s is out of date. Run: go run ./tools/stylettscatalog", name)
		}
	}
}

func TestBundled(t *testing.T) {
	file := func(path, variant, language string) core.File {
		return core.File{Path: path, Source: "hf", Variants: []string{variant}, Languages: []string{language}}
	}
	spec := &core.ModelSpec{
		ID: "x", DefaultLanguage: "en-US",
		Variants: []core.Variant{{ID: "a"}, {ID: "b", Recommended: true}},
		Sources:  map[string]core.Source{"hf": {Repo: "o/r", Revision: "123"}},
		Files:    []core.File{file("a.onnx", "a", "en-US"), file("b.onnx", "b", "en-US"), file("c.onnx", "b", "fr-FR")},
	}
	got := bundled(spec)
	if len(got) != 1 || got[0].URL != "https://huggingface.co/o/r/resolve/123/b.onnx" || got[0].Path != "b.onnx" {
		t.Errorf("got %+v", got)
	}
}

func TestKokoroVoiceNames(t *testing.T) {
	v, err := kokoroVoice("bf_emma")
	if err != nil || v.Name != "Emma" || v.Languages[0] != "en-GB" || v.Gender != "female" || v.Quality != "high" {
		t.Errorf("got %+v, %v", v, err)
	}
	for _, bad := range []string{"jf_alpha", "ax_adam", "af-heart"} {
		if _, err := kokoroVoice(bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func TestFileOfUnknownLanguage(t *testing.T) {
	src := repository{Repo: "o/r", Revision: "x", Files: []file{{Path: "model_fr.onnx"}, {Path: "model_xx.onnx"}}}
	if _, err := kittenSpec(src); err == nil {
		t.Error("no error")
	}
}

// A version that cannot be downloaded must not be offered.
func TestKokoroSmallWaitsUntilPublished(t *testing.T) {
	src := repository{Repo: "o/r", Revision: "x", Own: []file{{Path: "small.onnx", Bytes: 1}}}
	for _, published := range []bool{false, true} {
		src.OwnPublished = published
		spec, err := kokoroSpec(src)
		if err != nil {
			t.Fatal(err)
		}
		if got := spec.Variant("small") != nil && len(spec.Files) == 1; got != published {
			t.Errorf("published %v, offered %v", published, got)
		}
	}
}
