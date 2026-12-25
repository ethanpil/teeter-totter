package main

import (
	"bytes"
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func TestFileIsUpToDate(t *testing.T) {
	want, err := build("files.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../catalog/phonon.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Error("catalog/phonon.json is out of date. Run: go run ./tools/phononcatalog")
	}
}

func voiceFiles() []file {
	var out []file
	for _, v := range voiceList {
		out = append(out, file{Path: "voices/" + v.remote + ".bin"})
	}
	return out
}

func TestAddFiles(t *testing.T) {
	spec := describe()
	err := addFiles(&spec, list{
		Model:     repository{Files: []file{{Path: "tokenizer.json"}}},
		Voices:    repository{Files: voiceFiles()},
		Converted: []file{{Path: "flow_lm_w16.onnx"}, {Path: "flow_lm_int8rr.onnx"}, {Path: "mimi_decoder_w16.onnx"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for variant, want := range map[string][]string{
		full:    {"flow_lm_w16.onnx", "mimi_decoder_w16.onnx", "tokenizer.json"},
		compact: {"flow_lm_int8rr.onnx", "mimi_decoder_w16.onnx", "tokenizer.json"},
	} {
		var got []string
		for _, f := range spec.Needed(core.Choice{Variant: variant, Language: "en", Voice: defaultVoice}) {
			got = append(got, f.Path)
		}
		if len(got) != 3+len(voiceList) || !slices.Equal(got[:3], want) {
			t.Errorf("%s: got %q", variant, got)
		}
	}
	for _, f := range spec.Files {
		if f.Path == "voices/russell.bin" && (f.Remote != "voices/_6Aslh2DxfmnRLmP.bin" || f.Mirror != "phonon-russell.bin") {
			t.Errorf("got %+v", f)
		}
	}
}

func TestRefusesOtherVoices(t *testing.T) {
	for name, files := range map[string][]file{
		"one missing":  voiceFiles()[1:],
		"one too many": append(voiceFiles(), file{Path: "voices/unknown.bin"}),
	} {
		spec := describe()
		if addFiles(&spec, list{Voices: repository{Files: files}}) == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestVoices(t *testing.T) {
	if len(voiceList) != 42 {
		t.Errorf("%d voices", len(voiceList))
	}
	list := voices()
	if list[0].ID != defaultVoice || !list[0].Default {
		t.Errorf("the first voice is %+v", list[0])
	}
	simple := regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
	for _, v := range list {
		if !simple.MatchString(v.ID) {
			t.Errorf("%q cannot be a file name everywhere", v.ID)
		}
	}
	for _, id := range featured {
		if !slices.ContainsFunc(list, func(v core.Voice) bool { return v.ID == id }) {
			t.Errorf("there is no voice %q", id)
		}
	}
}
