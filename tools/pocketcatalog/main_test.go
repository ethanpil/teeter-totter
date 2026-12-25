package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func TestFileIsUpToDate(t *testing.T) {
	want, err := build("files.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../catalog/pocket.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Error("catalog/pocket.json is out of date. Run: go run ./tools/pocketcatalog")
	}
}

func TestAddFiles(t *testing.T) {
	spec := describe()
	err := addFiles(&spec, repository{Files: []file{
		{Path: "english_2026-10/tokenizer.model", SHA256: "1"},
		{Path: "english_2026-10/mimi_encoder_int8.onnx", SHA256: "2"},
		{Path: "english_7m_refl_2026-10/tokenizer.model", SHA256: "1"},
		{Path: "english_7m_refl_2026-10/mimi_encoder_int8.onnx", SHA256: "3"},
		{Path: "french/tokenizer.model", SHA256: "1"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	needed := func(c core.Choice) string {
		var out []string
		for _, f := range spec.Needed(c) {
			out = append(out, f.Path)
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct {
		choice core.Choice
		want   string
	}{
		{core.Choice{Variant: tiny, Language: "en"}, "english_2026-10/tokenizer.model"},
		{core.Choice{Variant: tiny, Language: "en", Cloning: true}, "english_2026-10/tokenizer.model english_7m_refl_2026-10/mimi_encoder_int8.onnx"},
		{core.Choice{Variant: standard, Language: "fr"}, "french/tokenizer.model"},
	} {
		if got := needed(c.choice); got != c.want {
			t.Errorf("%+v: got %q, want %q", c.choice, got, c.want)
		}
	}
}

// Voices without a clear licence must never get in with a new list of files.
func TestRefusesUnknownFiles(t *testing.T) {
	for _, path := range []string{"french/voices/cosette.bin", "klingon/tokenizer.model"} {
		spec := describe()
		if addFiles(&spec, repository{Files: []file{{Path: path}}}) == nil {
			t.Errorf("%s: no error", path)
		}
	}
}
