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
		Tagline:     "Laughs and copies voices",
		Description: "Lively English speech with sounds such as a laugh or a sigh. It can copy a voice from a short recording. It needs a fast computer.",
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
		Tips: []string{
			"This is the slowest of the models. Test the speed first, and turn on Faster decoding if it is too slow for you.",
			"Sound tags work best between two sentences of normal length. Another try often gives a better sound.",
			"To use your own voice, record 10 to 15 seconds in a quiet room. The model needs more than 5 seconds, and does not use more than 15.",
			"Every result is a little different. If a word sounds wrong, make that part again. The same seed gives the same words at the same pace, but small details of the sound still change.",
			"There is no speed control. Record a voice that speaks at the pace you want.",
			"Tags for a style, such as [whispering] or [angry], had no dependable effect in our tests, so they are not offered.",
			"The makers' own program marks its sound with a watermark that cannot be heard. This app does not add one.",
			"Copy a voice only when its owner has clearly agreed, and never to deceive anybody with it.",
		},
		// Speed: 2 threads of a 2.1 GHz Xeon that was made to work like a Core i5 with
		// AVX2 but nothing newer. With AVX alone the compressed version needs 3.8 and the
		// full one 1.95. Memory: the most that 300 letters needed, or taking in a new
		// recording after some speech, which is the most in full size.
		Variants: []core.Variant{
			{ID: compressed, Label: "Compressed", PeakMemoryMB: 1400, RTF: 1.45, Recommended: true, Needs: []string{"AVX2", "DOTPROD"},
				Help: "The better choice for most computers. It needs a processor with AVX2, which most have since about 2015. Without it, this version is very slow."},
			{ID: full, Label: "Full size", PeakMemoryMB: 2400, RTF: 1.8,
				Help: "For older processors without AVX2, where it is faster than the compressed version. Twice the download, and speech recognition understands both equally well."},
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
		slider("temperature", "Variety", "Low values sound even, and high values more lively. Very high ones can garble words.", 0.4, 1.2, 0.05, 0.8, ""),
		slider("section_silence", "Pause between parts", "Silence between the parts that a long text is divided into.", 0, 2, 0.05, 0.25, "s"),
		toggle("faster", "Faster decoding", "Turns speech into sound with a third less work. The voice can be a little less like the original.", 0),
		advanced(slider("top_p", "Choose from the likeliest", "At every step the model only chooses from the likeliest sounds that together have this share. 1 allows all.", 0.5, 1, 0.01, 0.95, "")),
		advanced(slider("top_k", "Number of choices", "At every step the model chooses from at most this many sounds. Fewer sound more even.", 1, 1000, 1, 1000, "")),
		advanced(slider("repetition_penalty", "Avoid repeats", "Makes sounds that were used before less likely. 1 turns it off. Without it the model can get stuck.", 1, 1.5, 0.05, 1.2, "")),
		advanced(toggle("unstick", "Get unstuck", "When the model repeats the same sound for more than half a second, it has to choose another one. Without this it can stay silent until the length limit, mostly when Variety is low.", 1)),
		advanced(slider("shortest", "Guard against early stops", "The model may not stop before it has made this share of the usual shortest speech. Without it, the rest of a text can go missing after a sound tag. 0 turns it off.", 0, 1.5, 0.05, 1, "x")),
		advanced(slider("length_limit", "Length limit", "The model is stopped if it speaks much longer than the text should take. Raise this if slow speech is cut off.", 0.5, 3, 0.25, 1, "x")),
		advanced(slider("section_length", "Longest part", "Longer text is divided into parts of at most this many letters. Short parts are ready sooner, and long ones flow better.", 50, 300, 10, 300, "letters")),
		advanced(toggle("prepare", "Prepare the text", "Writes quotation marks, dashes, colons and the first capital the way the model learned them, and ends with a full stop.", 1)),
		advanced(slider("clone_seconds", "Recording to use", "For your own voices: how much of the recording the model listens to, from the start.", 6, 15, 1, 15, "s")),
		advanced(toggle("clone_level", "Even out the recording", "For your own voices: brings the recording to the loudness that the makers use.", 1)),
	}
}

// tags are the sounds that made a difference in 42 clips each. The tips say how
// often a speech recognition or a classifier of sounds heard the right one. Where
// neither ever did, the tag does not count as tested.
func tags() []core.Tag {
	return []core.Tag{
		{ID: "laugh", Text: "[laugh]", Label: "Laugh", Tested: true, Tip: "It varies a lot. A sound is always added, but a program that recognises sounds took only 1 of 7 tries for a laugh. Make the part again if you do not like it."},
		{ID: "chuckle", Text: "[chuckle]", Label: "Chuckle", Tip: "Unproven. Something short is added, but our tests could not tell that it is a chuckle."},
		{ID: "sigh", Text: "[sigh]", Label: "Sigh", Tested: true, Tip: "A sigh of about a second. A program that recognises sounds found it in about half of our tries."},
		{ID: "gasp", Text: "[gasp]", Label: "Gasp", Tested: true, Tip: "Weak. A short breath. A program that recognises sounds found it in about 2 of 10 tries."},
		{ID: "groan", Text: "[groan]", Label: "Groan", Tested: true, Tip: "Often an \"ugh\" or \"oh\". Put it after a sentence of normal length."},
		{ID: "cough", Text: "[cough]", Label: "Cough", Tested: true, Tip: "Weak. A program that recognises sounds found it in about 1 of 10 tries. Put it after a sentence of normal length."},
		{ID: "clear_throat", Text: "[clear throat]", Label: "Clear throat", Tested: true, Tip: "Weak. A program that recognises sounds found it in about 1 of 10 tries."},
		{ID: "sniff", Text: "[sniff]", Label: "Sniff", Tip: "Unproven. Something short is added, but our tests could not tell that it is a sniff."},
		{ID: "shush", Text: "[shush]", Label: "Shush", Tested: true, Tip: "The best of them. Speech recognition heard \"shh\" almost every time."},
	}
}

func voices() []core.Voice {
	reader := func(id, name, gender, pitch string) core.Voice {
		return core.Voice{
			ID: id, Name: name, Gender: gender, Description: "Recorded in English, " + pitch + " pitch",
			Licence: "CC0 1.0", LicenceURL: "https://creativecommons.org/publicdomain/zero/1.0/",
		}
	}
	first := reader("caro_davy", "Caro Davy", "female", "high")
	first.Default, first.Featured = true, true
	return []core.Voice{
		first,
		reader("bill_boerst", "Bill Boerst", "male", "medium"),
		reader("peter_yearsley", "Peter Yearsley", "male", "low"),
		reader("stuart_bell", "Stuart Bell", "male", "medium"),
		{ID: "resemble", Name: "Resemble", Description: "The makers' own example. They do not say who speaks"},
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
