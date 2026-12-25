package main

import (
	"fmt"
	"path"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const (
	full  = "full"
	small = "small"
)

// describe returns everything about Supertonic 3 except its files.
func describe() core.ModelSpec {
	return core.ModelSpec{
		ID:          "supertonic",
		Name:        "Supertonic 3",
		Engine:      "supertonic",
		Order:       40,
		Tagline:     "31 languages, and it can laugh",
		Description: "Clear speech in 31 languages with ten voices, each of which speaks every language. Mix two or more voices to make a new one.",
		Homepage:    "https://huggingface.co/Supertone/supertonic-3",
		Licence:     licence(),
		SampleRate:  44100, PreferMirror: true,
		Languages: languages(), DefaultLanguage: "en",
		Capabilities: core.Capabilities{Blend: true, Seed: true},
		Controls:     controls(),
		Tags:         tags(),
		Tips:         tips(),
		Variants:     variants(),
		Voices:       voices(),
		Chunk:        core.Chunk{Target: 200, Max: 300, Gap: 0.3},
		// In six languages 22 of 72 clips with digits had a wrong number, and only 4
		// with the numbers as words. The euro sign is not spoken either.
		Options: map[string]any{"spellNumbers": true},
		Notice:  "The maker, Supertone, stopped work on this model in September 2026, so faults in it will not be fixed.",
	}
}

func languages() []core.Language {
	// The makers ask for shorter parts in these two, whose letters say more.
	shorter := map[string]int{"ja": 120, "ko": 120}
	var out []core.Language
	for _, line := range []string{
		"en English", "ar Arabic", "bg Bulgarian", "hr Croatian", "cs Czech", "da Danish", "nl Dutch", "et Estonian",
		"fi Finnish", "fr French", "de German", "el Greek", "hi Hindi", "hu Hungarian", "id Indonesian", "it Italian",
		"ja Japanese", "ko Korean", "lv Latvian", "lt Lithuanian", "pl Polish", "pt Portuguese", "ro Romanian",
		"ru Russian", "sk Slovak", "sl Slovenian", "es Spanish", "sv Swedish", "tr Turkish", "uk Ukrainian", "vi Vietnamese",
	} {
		code, name, _ := strings.Cut(line, " ")
		out = append(out, core.Language{Code: code, Name: name, ChunkMax: shorter[code]})
	}
	return append(out, core.Language{Code: "und", Name: "Not sure, or mixed", Native: "na"})
}

func voices() []core.Voice {
	var out []core.Voice
	for _, v := range []struct{ id, description string }{ // from docs/voices.md of the makers' Python package
		{"M1", "Lively and confident, with a clear, standard tone"},
		{"M2", "Deep, calm and serious"},
		{"M3", "Polished and trustworthy, for presentations. The fastest speaker"},
		{"M4", "Soft, youthful and friendly"},
		{"M5", "Warm and soft-spoken, for storytelling"},
		{"F1", "Calm and steady, slightly low"},
		{"F2", "Bright, cheerful and youthful"},
		{"F3", "Clear, professional announcer"},
		{"F4", "Crisp, confident and expressive"},
		{"F5", "Kind, gentle and soothing"},
	} {
		gender := map[byte]string{'F': "female", 'M': "male"}[v.id[0]]
		out = append(out, core.Voice{ID: v.id, Name: v.id, Gender: gender, Description: v.description, Default: v.id == "M1"})
	}
	return out
}

// addFiles puts the files that the versions share at the top of the model's
// folder, and the others into a folder for each version.
func addFiles(spec *core.ModelSpec, l lists) error {
	spec.Sources = map[string]core.Source{
		"hf":    {Repo: l.Official.Repo, Revision: l.Official.Revision},
		"small": {Repo: l.Compressed.Repo, Revision: l.Compressed.Revision},
	}
	for _, f := range l.Official.Files {
		name := path.Base(f.Path)
		file := core.File{Path: name, Source: "hf"}
		switch {
		case path.Dir(f.Path) == "voice_styles":
			file.Path = "voices/" + name
			if spec.Voice(strings.TrimSuffix(name, ".json")) == nil {
				return fmt.Errorf("%s belongs to no voice", f.Path)
			}
		case differs(f.Path, l.Compressed):
			file.Path, file.Variants = full+"/"+name, []string{full}
		}
		file.URLs = []string{"https://huggingface.co/" + l.Archive.Repo + "/resolve/" + l.Archive.Revision + "/" + f.Path}
		spec.Files = append(spec.Files, finish(file, f))
	}
	for _, f := range l.Compressed.Files {
		file := core.File{Path: small + "/" + path.Base(f.Path), Source: "small", Variants: []string{small}}
		spec.Files = append(spec.Files, finish(file, f))
	}
	return nil
}

func differs(name string, compressed repository) bool {
	for _, f := range compressed.Files {
		if f.Path == name {
			return true
		}
	}
	return false
}

func finish(file core.File, f file) core.File {
	file.Bytes, file.SHA256 = f.Bytes, f.SHA256
	if file.Path != f.Path {
		file.Remote = f.Path
	}
	file.Mirror = "supertonic-3-" + strings.ReplaceAll(file.Path, "/", "-")
	return file
}
