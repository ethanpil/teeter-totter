package main

import (
	"path"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const (
	customVoice = "customvoice"
	voiceDesign = "voicedesign"

	// Letters in the longest part. A described voice may change with every part,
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
		Tagline:     "Slow · 10 languages · Speaking style · Described voices",
		Description: "Slow · 10 languages · Speaking style · Described voices",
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
		{Code: "und", Name: "Automatic", ChunkMax: 400}, // it may be Chinese
	}
}

func variants() []core.Variant {
	needs := []string{"AVX2", "DOTPROD"}
	return []core.Variant{
		{ID: customVoice, Label: "Ready-made voice", PeakMemoryMB: 2700, RTF: 3, Recommended: true, Needs: needs},
		{ID: voiceDesign, Label: "Described voice", PeakMemoryMB: 2700, RTF: 3, Needs: needs, VoiceDesign: true,
			Defaults: map[string]float64{"section_length": longestPart}},
	}
}

func controls() []core.Control {
	advanced := func(c core.Control) core.Control { c.Advanced = true; return c }
	slider := func(id, label, help string, least, most, step, usual float64, unit string) core.Control {
		return core.Control{ID: id, Label: label, Help: help, Type: "range", Min: least, Max: most, Step: step, Default: usual, Unit: unit}
	}
	return []core.Control{
		slider("temperature", "Variety", "How much results differ", 0.1, 1.5, 0.05, 0.9, ""),
		slider("section_silence", "Pause between parts", "", 0, 2, 0.05, 0.25, "s"),
		advanced(slider("top_k", "Top K", "", 1, 100, 1, 50, "")),
		advanced(slider("top_p", "Top P", "", 0.1, 1, 0.05, 1, "")),
		advanced(slider("repetition_penalty", "Repetition penalty", "", 1, 1.5, 0.01, 1.05, "")),
		advanced(slider("detail_temperature", "Detail variety", "Only for the fine detail of the voice", 0.1, 1.5, 0.05, 0.9, "")),
		advanced(slider("detail_top_k", "Detail Top K", "", 1, 100, 1, 50, "")),
		advanced(slider("detail_top_p", "Detail Top P", "", 0.1, 1, 0.05, 1, "")),
		advanced(slider("length_limit", "Length limit", "Raise it if slow speech is cut off", 0.5, 3, 0.25, 1, "x")),
		advanced(slider("section_length", "Longest part", "", 50, longestPart, 10, usualPart, "characters")),
		advanced(core.Control{ID: "prepare", Label: "Prepare text", Help: "Adapts punctuation to the model", Type: "toggle", Max: 1, Step: 1, Default: 1}),
		advanced(slider("decode_block", "Decoding block", "Larger blocks need more memory", 25, 300, 25, 150, "frames")),
		advanced(slider("decode_before", "Block overlap", "Raise it if you hear clicks", 0, 100, 5, 25, "frames")),
	}
}

func voices() []core.Voice {
	voice := func(id, name, gender, native, description string) core.Voice {
		return core.Voice{ID: id, Name: name, Gender: gender, Quality: native, Description: description}
	}
	list := []core.Voice{
		voice("ryan", "Ryan", "male", "English", "Dynamic and rhythmic"),
		voice("aiden", "Aiden", "male", "English", "American · Sunny and clear"),
		voice("vivian", "Vivian", "female", "Chinese", "Young · Bright and slightly edgy"),
		voice("serena", "Serena", "female", "Chinese", "Young · Warm and gentle"),
		voice("uncle_fu", "Uncle Fu", "male", "Chinese", "Mature · Low and mellow"),
		voice("dylan", "Dylan", "male", "Chinese (Beijing)", "Young · Clear and natural"),
		voice("eric", "Eric", "male", "Chinese (Sichuan)", "Lively and slightly husky"),
		voice("ono_anna", "Ono Anna", "female", "Japanese", "Playful and light"),
		voice("sohee", "Sohee", "female", "Korean", "Warm and emotional"),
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
