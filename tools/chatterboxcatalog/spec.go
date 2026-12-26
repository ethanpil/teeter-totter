package main

import (
	"path"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const (
	compressed = "int8"
	full       = "full"

	english = "en"
)

// describe returns everything about Chatterbox Nano except its files.
func describe() core.ModelSpec {
	return core.ModelSpec{
		ID:          "chatterbox",
		Name:        "Chatterbox Nano",
		Engine:      "chatterbox",
		Order:       70,
		Tagline:     "Slow · English only · Voice cloning · Sound tags",
		Description: "Slow · English only · Voice cloning · Sound tags",
		Homepage:    "https://huggingface.co/ResembleAI/chatterbox-nano",
		Licence: core.Licence{
			Name: "MIT", URL: "https://huggingface.co/KitsuMate/chatterbox-nano-v2-onnx/blob/851210533a5bcb4ad78e3ada6d527482dd1a31e7/LICENSE",
			Attribution: "Chatterbox Nano by Resemble AI. Converted to ONNX by KitsuMate. Voices: Resemble AI, and Voice-Zero (LibriVox).",
		},
		SampleRate: 24000, PreferMirror: true,
		Languages:       []core.Language{{Code: english, Name: "English"}},
		DefaultLanguage: english,
		Capabilities:    core.Capabilities{Cloning: true, Seed: true},
		Controls:        controls(),
		Tags:            tags(),
		// Speed: 2 threads of a 2.1 GHz Xeon that was made to work like a Core i5 with
		// AVX2 but nothing newer. With AVX alone the compressed version needs 3.8 and the
		// full one 1.95. Memory: the most that 300 letters needed, or taking in a new
		// recording after some speech, which is the most in full size.
		Variants: []core.Variant{
			{ID: compressed, Label: "Small", PeakMemoryMB: 1400, RTF: 1.45, Recommended: true, Needs: []string{"AVX2", "DOTPROD"}},
			{ID: full, Label: "Full", PeakMemoryMB: 2400, RTF: 1.8},
		},
		Voices: voices(),
		Chunk:  core.Chunk{Target: 220, Max: 300, Gap: 0.25},
	}
}

func controls() []core.Control {
	advanced := func(c core.Control) core.Control { c.Advanced = true; return c }
	slider := func(id, label, help string, least, most, step, usual float64, unit string) core.Control {
		return core.Control{ID: id, Label: label, Help: help, Type: "range", Min: least, Max: most, Step: step, Default: usual, Unit: unit}
	}
	toggle := func(id, label, help string, usual float64) core.Control {
		return core.Control{ID: id, Label: label, Help: help, Type: "toggle", Min: 0, Max: 1, Step: 1, Default: usual}
	}
	return []core.Control{
		slider("temperature", "Variety", "How much results differ", 0.4, 1.2, 0.05, 0.8, ""),
		slider("section_silence", "Pause between parts", "", 0, 2, 0.05, 0.25, "s"),
		toggle("faster", "Fast mode", "Voice may differ a little", 0),
		advanced(slider("top_p", "Top P", "", 0.5, 1, 0.01, 0.95, "")),
		advanced(slider("top_k", "Top K", "", 1, 1000, 1, 1000, "")),
		advanced(slider("repetition_penalty", "Repetition penalty", "", 1, 1.5, 0.05, 1.2, "")),
		advanced(toggle("unstick", "Prevent stuck sounds", "", 1)),
		advanced(slider("shortest", "Shortest speech", "Raise it if speech stops too early", 0, 1.5, 0.05, 1, "x")),
		advanced(slider("length_limit", "Length limit", "Raise it if slow speech is cut off", 0.5, 3, 0.25, 1, "x")),
		advanced(slider("section_length", "Longest part", "", 50, 300, 10, 300, "characters")),
		advanced(toggle("prepare", "Prepare text", "Adapts punctuation to the model", 1)),
		advanced(slider("clone_seconds", "Recording used", "Only for your voices", 6, 15, 1, 15, "s")),
		advanced(toggle("clone_level", "Even out recording", "Only for your voices", 1)),
	}
}

// tags are the sounds that made a difference in 42 clips each. The tips say how
// often a speech recognition or a classifier of sounds heard the right one. Where
// neither ever did, the tag does not count as tested.
func tags() []core.Tag {
	return []core.Tag{
		{ID: "laugh", Text: "[laugh]", Label: "Laugh", Tested: true, Tip: "Often fails"},
		{ID: "chuckle", Text: "[chuckle]", Label: "Chuckle"},
		{ID: "sigh", Text: "[sigh]", Label: "Sigh", Tested: true, Tip: "Often fails"},
		{ID: "gasp", Text: "[gasp]", Label: "Gasp", Tested: true, Tip: "Often fails"},
		{ID: "groan", Text: "[groan]", Label: "Groan", Tested: true},
		{ID: "cough", Text: "[cough]", Label: "Cough", Tested: true, Tip: "Often fails"},
		{ID: "clear_throat", Text: "[clear throat]", Label: "Clear throat", Tested: true, Tip: "Often fails"},
		{ID: "sniff", Text: "[sniff]", Label: "Sniff"},
		{ID: "shush", Text: "[shush]", Label: "Shush", Tested: true},
	}
}

func voices() []core.Voice {
	reader := func(id, name, gender, pitch string) core.Voice {
		return core.Voice{
			ID: id, Name: name, Gender: gender, Description: pitch + " pitch",
			Licence: "CC0 1.0", LicenceURL: "https://creativecommons.org/publicdomain/zero/1.0/",
		}
	}
	first := reader("caro_davy", "Caro Davy", "female", "High")
	first.Default, first.Featured = true, true
	return []core.Voice{
		first,
		reader("bill_boerst", "Bill Boerst", "male", "Medium"),
		reader("peter_yearsley", "Peter Yearsley", "male", "Low"),
		reader("stuart_bell", "Stuart Bell", "male", "Medium"),
		{ID: "resemble", Name: "Resemble"},
	}
}

func addFiles(spec *core.ModelSpec, src repository) {
	spec.Sources = map[string]core.Source{"hf": {Repo: src.Repo, Revision: src.Revision}}
	add := func(f file, source string) {
		name := path.Base(f.Path)
		spec.Files = append(spec.Files, core.File{
			Path: f.Path, Bytes: f.Bytes, SHA256: f.SHA256, Source: source,
			Mirror:   "chatterbox-" + strings.ReplaceAll(name, "_", "-"),
			Variants: variantsOf(name),
			Cloning:  strings.HasPrefix(name, "speech_encoder"),
		})
	}
	for _, f := range src.Files {
		add(f, "hf")
	}
	for _, f := range src.Converted {
		add(f, "")
	}
}

// variantsOf returns which variants need a file; none means all.
func variantsOf(name string) []string {
	switch {
	case strings.Contains(name, "_int8"):
		return []string{compressed}
	case strings.HasPrefix(name, "language_model"), strings.HasPrefix(name, "conditional_decoder"), strings.HasPrefix(name, "speech_encoder"):
		return []string{full}
	}
	return nil
}
