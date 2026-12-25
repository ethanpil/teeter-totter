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
	got, err := os.ReadFile("../../catalog/chatterbox.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Error("catalog/chatterbox.json is out of date. Run: go run ./tools/chatterboxcatalog")
	}
}

func TestAddFiles(t *testing.T) {
	spec := describe()
	addFiles(&spec, repository{
		Files: []file{{Path: "tokenizer.json"}, {Path: "onnx/language_model.onnx"}, {Path: "onnx/language_model_int8_mixed.onnx.data"},
			{Path: "onnx/speech_encoder.onnx"}},
		Converted: []file{{Path: "onnx/speech_encoder_int8.onnx"}},
	})
	for _, c := range []struct {
		choice core.Choice
		want   string
	}{
		{core.Choice{Variant: compressed}, "tokenizer.json onnx/language_model_int8_mixed.onnx.data"},
		{core.Choice{Variant: full}, "tokenizer.json onnx/language_model.onnx"},
		{core.Choice{Variant: compressed, Cloning: true}, "tokenizer.json onnx/language_model_int8_mixed.onnx.data onnx/speech_encoder_int8.onnx"},
		{core.Choice{Variant: full, Cloning: true}, "tokenizer.json onnx/language_model.onnx onnx/speech_encoder.onnx"},
	} {
		var got []string
		for _, f := range spec.Needed(c.choice) {
			got = append(got, f.Path)
			if (f.Source == "") != (f.Path == "onnx/speech_encoder_int8.onnx") || f.Mirror == "" {
				t.Errorf("%s comes from %q and %q", f.Path, f.Source, f.Mirror)
			}
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%+v: got %q, want %q", c.choice, got, c.want)
		}
	}
}
