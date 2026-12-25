package main

import (
	"fmt"
	"path"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func kittenSpec(src repository) (core.ModelSpec, error) {
	spec := core.ModelSpec{
		ID:          "kitten",
		Name:        "Kitten TTS 2 Nano",
		Engine:      "kitten",
		Order:       10,
		Tagline:     "Tiny and quick. English is included",
		Description: "A very small model that runs on almost any computer. English comes with the app, and each other language is a small download.",
		Homepage:    "https://huggingface.co/KittenML/kitten-tts-2-nano",
		Licence:     core.Licence{Name: "Apache 2.0", URL: "https://huggingface.co/KittenML/kitten-tts-2-nano/blob/main/README.md"},
		SampleRate:  24000,
		Languages: []core.Language{
			{Code: "en-US", Name: "English (US)", Native: "en-us"},
			{Code: "fr-FR", Name: "French", Native: "fr"},
			{Code: "de-DE", Name: "German", Native: "de"},
			{Code: "hi-IN", Name: "Hindi", Native: "hi"},
			{Code: "it-IT", Name: "Italian", Native: "it"},
			{Code: "pt-BR", Name: "Portuguese (Brazil)", Native: "pt-br"},
			{Code: "ru-RU", Name: "Russian", Native: "ru"},
			{Code: "es-ES", Name: "Spanish", Native: "es"},
		},
		DefaultLanguage: "en-US",
		Capabilities:    core.Capabilities{Phonemes: true},
		Controls: []core.Control{
			speed("Words can go missing above about 1.5."),
			partLength(500, 350, "Longer text is divided into parts of at most this many sounds. Try a lower number if words go missing."),
		},
		Tags: []core.Tag{},
		Tips: []string{
			"Write whole sentences with their marks. Single words can sound odd.",
			"The English voices play a part, such as a sports announcer or a museum guide. Try several, because they differ a lot.",
			"To fix a word, write it as [word](/phonemes/), for example [tomato](/təmˈɑːtoʊ/).",
			"Commas and full stops shape the rhythm. There are no sound effects such as laughing.",
		},
		Variants: []core.Variant{ // measured as for Kokoro; the memory of "small" is taken from "standard"
			{ID: "standard", Label: "Standard", Help: "The makers' usual version.", PeakMemoryMB: 590, RTF: 0.16, Recommended: true},
			{ID: "small", Label: "Small", Help: "Half the download, with nearly the same sound and speed.", PeakMemoryMB: 590, RTF: 0.16},
		},
		Sources: map[string]core.Source{"hf": {Repo: src.Repo, Revision: src.Revision}},
		Chunk:   core.Chunk{Target: 200, Max: 300, Gap: 0.15},
	}
	for _, l := range spec.Languages {
		spec.Voices = append(spec.Voices, kittenVoices[l.Code]...)
	}
	for _, f := range src.Files {
		file := convert(f, "kitten-nano-")
		stem := strings.TrimSuffix(path.Base(f.Path), path.Ext(f.Path))
		stem, small := strings.CutSuffix(stem, "_int4")
		code, err := kittenLanguage(spec.Languages, stem[strings.LastIndex(stem, "_")+1:])
		if err != nil {
			return spec, fmt.Errorf("%s: %w", f.Path, err)
		}
		file.Languages = []string{code}
		switch {
		case small:
			file.Variants = []string{"small"}
		case path.Ext(f.Path) == ".onnx":
			file.Variants = []string{"standard"}
		}
		spec.Files = append(spec.Files, file)
	}
	return spec, nil
}

func kittenLanguage(languages []core.Language, short string) (string, error) {
	for _, l := range languages {
		if strings.HasPrefix(l.Code, short+"-") {
			return l.Code, nil
		}
	}
	return "", fmt.Errorf("no language %q", short)
}

// kittenVoices has the names and descriptions of config.json. The first voice of
// a language is its default.
var kittenVoices = map[string][]core.Voice{
	"en-US": kittenGroup("en-US",
		"grace f Soothing nurse", "danny m Cheerful podcast host", "eleanor f Somber historian", "max m Energetic sports announcer",
		"martha f Weathered radio journalist", "serena f Gentle yoga instructor", "iris f Hushed museum guide",
		"edith f Soft, elderly grandmother", "otis m Rumbling blues musician", "vincent m Hushed museum guide"),
	"de-DE": kittenGroup("de-DE", "anna f", "lukas m", "mia f", "paul m"),
	"es-ES": kittenGroup("es-ES", "sofia f", "pablo m", "elena f", "mateo m"),
	"fr-FR": kittenGroup("fr-FR", "juliette f", "gabriel m", "nicolas m"),
	"hi-IN": kittenGroup("hi-IN", "priya f", "arjun m", "ananya f", "vikram m"),
	"it-IT": kittenGroup("it-IT", "francesca f", "alessandro m", "giorgio m", "davide m"),
	"pt-BR": kittenGroup("pt-BR", "juliana f", "gustavo m", "larissa f", "caio m"),
	"ru-RU": kittenGroup("ru-RU", "olga f", "sergei m", "tatiana f", "alexei m"),
}

// kittenGroup reads lines of the form "id f|m description".
func kittenGroup(language string, voices ...string) []core.Voice {
	var out []core.Voice
	for i, line := range voices {
		id, rest, _ := strings.Cut(line, " ")
		gender, description, _ := strings.Cut(rest, " ")
		out = append(out, core.Voice{
			ID: id, Name: strings.ToUpper(id[:1]) + id[1:], Languages: []string{language},
			Gender: map[string]string{"f": "female", "m": "male"}[gender], Description: description,
			Default: i == 0, Featured: i < 2,
		})
	}
	return out
}
