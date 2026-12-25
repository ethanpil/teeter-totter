package main

import (
	"path"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const (
	customVoice = "customvoice"
	voiceDesign = "voicedesign"

	// Letters in the longest part. A new part may get a new voice from VoiceDesign,
	// so its parts are as long as was tested.
	usualPart   = 400
	longestPart = 800
)

// describe returns everything about Qwen3-TTS except its files.
func describe() core.ModelSpec {
	return core.ModelSpec{
		ID:          "qwen",
		Name:        "Qwen3-TTS 1.7B",
		Engine:      "qwen",
		Order:       80,
		Tagline:     "Follows written instructions",
		Description: "Tell it in your own words how to speak, or describe a voice that it then invents. It speaks ten languages. It is large, and even on a fast computer it takes longer than the speech lasts.",
		Homepage:    "https://github.com/QwenLM/Qwen3-TTS",
		Licence: core.Licence{
			Name: "Apache 2.0", URL: "https://www.apache.org/licenses/LICENSE-2.0",
			Attribution: "Qwen3-TTS by the Qwen team of Alibaba Cloud. Converted to ONNX by QWEN TTS Studio (iNdioNicarao).",
		},
		SampleRate: 24000, PreferMirror: true,
		Languages:       languages(),
		DefaultLanguage: "en",
		Capabilities:    core.Capabilities{Instructions: true, Seed: true},
		Controls:        controls(),
		Tips:            tips(),
		Variants:        variants(),
		Voices:          voices(),
		Chunk:           core.Chunk{Target: longestPart, Max: longestPart, Gap: 0.25},
	}
}

func languages() []core.Language {
	return []core.Language{
		{Code: "en", Name: "English", Voice: "ryan"},
		{Code: "zh", Name: "Chinese", Voice: "vivian", ChunkMax: 300},
		{Code: "ja", Name: "Japanese", Voice: "ono_anna", ChunkMax: 300},
		{Code: "ko", Name: "Korean", Voice: "sohee", ChunkMax: 300},
		{Code: "de", Name: "German"},
		{Code: "fr", Name: "French"},
		{Code: "ru", Name: "Russian"},
		{Code: "pt", Name: "Portuguese"},
		{Code: "es", Name: "Spanish"},
		{Code: "it", Name: "Italian"},
		{Code: "und", Name: "Auto (the model finds out)", ChunkMax: 400}, // it may be Chinese
	}
}

func variants() []core.Variant {
	needs := []string{"AVX2", "DOTPROD"}
	return []core.Variant{
		{ID: customVoice, Label: "CustomVoice", PeakMemoryMB: 2700, RTF: 3, Recommended: true, Needs: needs,
			Help: "Nine ready-made voices that follow your instructions."},
		{ID: voiceDesign, Label: "VoiceDesign", PeakMemoryMB: 2700, RTF: 3, Needs: needs, VoiceDesign: true,
			Defaults: map[string]float64{"section_length": longestPart},
			Help:     "Invents a voice from your description. Every part of a long text may get a different voice, so this version is best for short texts."},
	}
}

func controls() []core.Control {
	advanced := func(c core.Control) core.Control { c.Advanced = true; return c }
	slider := func(id, label, help string, least, most, step, usual float64, unit string) core.Control {
		return core.Control{ID: id, Label: label, Help: help, Type: "range", Min: least, Max: most, Step: step, Default: usual, Unit: unit}
	}
	return []core.Control{
		slider("temperature", "Variety", "How freely the model chooses its sounds. Low values sound more even, high values differ more from clip to clip.", 0.1, 1.5, 0.05, 0.9, ""),
		slider("section_silence", "Pause between parts", "Silence between the parts that a long text is divided into.", 0, 2, 0.05, 0.25, "s"),
		advanced(slider("top_k", "Number of choices", "At every step the model chooses from at most this many sounds. Fewer sound more even.", 1, 100, 1, 50, "")),
		advanced(slider("top_p", "Choose from the likeliest", "At every step the model only chooses from the likeliest sounds that together have this share. 1 allows all.", 0.1, 1, 0.05, 1, "")),
		advanced(slider("repetition_penalty", "Avoid repeats", "Makes sounds that were used before less likely. 1 turns it off.", 1, 1.5, 0.01, 1.05, "")),
		advanced(slider("detail_temperature", "Detail: variety", "Like Variety, but for the fine detail of the voice. A small second network makes it after every step.", 0.1, 1.5, 0.05, 0.9, "")),
		advanced(slider("detail_top_k", "Detail: number of choices", "Like Number of choices, but for the fine detail.", 1, 100, 1, 50, "")),
		advanced(slider("detail_top_p", "Detail: choose from the likeliest", "Like Choose from the likeliest, but for the fine detail.", 0.1, 1, 0.05, 1, "")),
		advanced(slider("length_limit", "Length limit", "The model is stopped if it speaks much longer than the text should take. Raise this if slow speech is cut off.", 0.5, 3, 0.25, 1, "x")),
		advanced(slider("section_length", "Longest part", "Longer text is divided into parts of at most this many letters. Short parts are ready sooner. Long ones flow better, and VoiceDesign keeps one voice within a part.", 50, longestPart, 10, usualPart, "letters")),
		advanced(core.Control{ID: "prepare", Label: "Prepare the text", Help: "Makes one ellipsis of several in a row. The model likes to add an “uh” or a laugh there. One alone can cause it too, but does so less often.", Type: "toggle", Max: 1, Step: 1, Default: 1}),
		advanced(slider("decode_block", "Frames to decode at once", "The speech becomes sound in blocks of this many frames of 80 ms. More need more memory. The difference in sound is very small.", 25, 300, 25, 150, "frames")),
		advanced(slider("decode_before", "Frames to hear again", "How much of the block before is decoded again, so that the blocks fit together. 0 can be heard as a click.", 0, 100, 5, 25, "frames")),
	}
}

func tips() []string {
	return []string{
		"Say in plain words how it should sound. In our tests, “Speak extremely slowly and sadly, with long pauses.” made speech about 40 % longer, and “Speak very fast, excited and cheerful.” about 15 % shorter.",
		"“Shout in a furious, very angry voice.” raised the voice in three of four tries. If an instruction has no effect, generate again. Do not count on whispering, or on laughter on request.",
		"For VoiceDesign, describe age, pitch and mood: “A gravelly, very deep voice of an old sea captain.”, “A bright, high-pitched voice of a young girl, excited.” or “A calm British woman in her forties, reading an audiobook.”",
		"VoiceDesign invents the voice again for every part, and it may not be the same one. A part has up to 800 letters, fewer in Chinese, Japanese, Korean and with Auto. A pause that you type begins a new one. CustomVoice keeps its voices.",
		"Every voice speaks every language. The makers recommend the one that the list shows beside the voice.",
		"Leave out words in round brackets, such as (sighs). They garbled a clip in our tests.",
	}
}

func voices() []core.Voice {
	voice := func(id, name, gender, native, description string) core.Voice {
		return core.Voice{ID: id, Name: name, Gender: gender, Quality: native, Description: description}
	}
	list := []core.Voice{
		voice("ryan", "Ryan", "male", "English", "Dynamic, with a strong rhythm. His own language is English."),
		voice("aiden", "Aiden", "male", "English", "A sunny American voice with a clear middle range. His own language is English."),
		voice("vivian", "Vivian", "female", "Chinese", "Young, bright and slightly edgy. Her own language is Chinese."),
		voice("serena", "Serena", "female", "Chinese", "Young, warm and gentle. Her own language is Chinese."),
		voice("uncle_fu", "Uncle Fu", "male", "Chinese", "Seasoned, low and mellow. His own language is Chinese."),
		voice("dylan", "Dylan", "male", "Chinese, Beijing", "Young, clear and natural. His own language is Chinese, which he speaks in the Beijing dialect."),
		voice("eric", "Eric", "male", "Chinese, Sichuan", "Lively and slightly husky. His own language is Chinese, which he speaks in the Sichuan dialect."),
		voice("ono_anna", "Ono Anna", "female", "Japanese", "Playful and light. Her own language is Japanese."),
		voice("sohee", "Sohee", "female", "Korean", "Warm, with rich emotion. Her own language is Korean."),
	}
	list[0].Default = true
	return list
}

func addFiles(spec *core.ModelSpec, sources []repository) {
	spec.Sources = map[string]core.Source{}
	for _, src := range sources {
		spec.Sources[src.ID] = core.Source{Repo: src.Repo, Revision: src.Revision}
		for _, f := range src.Shared {
			spec.Files = append(spec.Files, core.File{Path: f.Path, Bytes: f.Bytes, SHA256: f.SHA256, Source: src.ID, Mirror: "qwen-" + plain(f.Path)})
		}
		add := func(f file, source string) {
			spec.Files = append(spec.Files, core.File{
				Path: src.ID + "/" + f.Path, Bytes: f.Bytes, SHA256: f.SHA256, Source: source, Remote: remote(f, source),
				Mirror: "qwen-" + src.ID + "-" + plain(f.Path), Variants: []string{src.ID},
			})
		}
		for _, f := range src.Files {
			add(f, src.ID)
		}
		for _, f := range src.Converted {
			add(f, "")
		}
	}
}

// remote returns the path in the repository, which our own files do not have.
func remote(f file, source string) string {
	if source == "" {
		return ""
	}
	return f.Path
}

// plain returns the name of a file as we write it in the release.
func plain(p string) string { return strings.ReplaceAll(path.Base(p), "_", "-") }
