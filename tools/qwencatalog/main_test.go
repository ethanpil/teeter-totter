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
	got, err := os.ReadFile("../../catalog/qwen.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Error("catalog/qwen.json is out of date. Run: go run ./tools/qwencatalog")
	}
}

func TestAddFiles(t *testing.T) {
	spec := describe()
	addFiles(&spec, []repository{
		{ID: customVoice, Shared: []file{{Path: "tokenizer.json"}}, Files: []file{{Path: "cp_heads/head_0_q8.onnx"}}, Converted: []file{{Path: "talker_q8.data"}}},
		{ID: voiceDesign, Files: []file{{Path: "cp_heads/head_0_q8.onnx"}}, Converted: []file{{Path: "talker_q8.data"}}},
	})
	for _, c := range []struct {
		choice core.Choice
		want   string
	}{
		{core.Choice{Variant: customVoice, Language: "en", Voice: "ryan"}, "tokenizer.json customvoice/cp_heads/head_0_q8.onnx customvoice/talker_q8.data"},
		{core.Choice{Variant: voiceDesign, Language: "en"}, "tokenizer.json voicedesign/cp_heads/head_0_q8.onnx voicedesign/talker_q8.data"},
	} {
		var got []string
		names := map[string]bool{}
		for _, f := range spec.Needed(c.choice) {
			got = append(got, f.Path)
			ours := strings.HasSuffix(f.Path, ".data")
			if (f.Source == "") != ours || (f.Remote == "") != (ours || f.Path == "tokenizer.json") || names[f.Mirror] {
				t.Errorf("%s comes from %q as %q, and from our release as %q", f.Path, f.Source, f.Remote, f.Mirror)
			}
			names[f.Mirror] = true
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%+v: got %q, want %q", c.choice, got, c.want)
		}
	}
}
