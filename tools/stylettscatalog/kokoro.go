package main

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func kokoroSpec(src repository) (core.ModelSpec, error) {
	spec := core.ModelSpec{
		ID:          "kokoro",
		Name:        "Kokoro 82M",
		Engine:      "kokoro",
		Order:       30,
		Tagline:     "Natural voices that you can mix",
		Description: "Clear, natural speech in seven languages and accents, with 41 voices in one download. Mix two or more voices to make a new one.",
		Homepage:    "https://huggingface.co/hexgrad/Kokoro-82M",
		Licence: core.Licence{
			Name:        "Apache 2.0",
			URL:         "https://huggingface.co/hexgrad/Kokoro-82M/blob/main/README.md",
			Attribution: "Kokoro-82M by hexgrad. ONNX version by onnx-community. Trained partly on the SIWIS French Speech Synthesis Database (CC BY 4.0, https://datashare.ed.ac.uk/handle/10283/2353) and on Koniwa (CC BY 3.0, https://github.com/koniwa/koniwa).",
		},
		SampleRate: 24000,
		Languages: []core.Language{
			{Code: "en-US", Name: "English (US)", Native: "en-us"},
			{Code: "en-GB", Name: "English (UK)", Native: "en-gb"},
			{Code: "es-ES", Name: "Spanish", Native: "es"},
			{Code: "fr-FR", Name: "French", Native: "fr"},
			{Code: "hi-IN", Name: "Hindi", Native: "hi"},
			{Code: "it-IT", Name: "Italian", Native: "it"},
			{Code: "pt-BR", Name: "Portuguese (Brazil)", Native: "pt-br"},
		},
		DefaultLanguage: "en-US",
		Capabilities:    core.Capabilities{Phonemes: true, Blend: true, Fixed: true},
		Controls: []core.Control{
			speed("Words can go missing above about 1.2."),
			partLength(510, 300, "Longer text is divided into parts of at most this many sounds. Short parts sound calmer, and long ones flow better but can sound rushed."),
		},
		Tags: []core.Tag{},
		Tips: []string{
			"Heart and Bella are the best voices, followed by Nicole and Emma. The makers grade the others lower.",
			"One or two whole sentences sound best. Single words can sound odd.",
			"Mix voices with weights, for example two parts Heart and one part Michael. Voices of the same language mix best.",
			"To fix a word, write it as [word](/phonemes/), for example [tomato](/təmˈɑːtoʊ/).",
			"Commas and full stops shape the rhythm. There are no sound effects such as laughing.",
			"The same text and settings always give the same sound.",
		},
		// Measured on Linux with 40 sections of up to 300 characters: peak memory of the whole
		// process with two threads, and processor time per second of sound with one.
		Variants: []core.Variant{
			{ID: "full", Label: "Full quality", Help: "The original model.", PeakMemoryMB: 1300, RTF: 0.75, Recommended: true},
		},
		Sources: map[string]core.Source{"hf": {Repo: src.Repo, Revision: src.Revision}},
		Chunk:   core.Chunk{Target: 200, Max: 300, Gap: 0.25},
		Notice:  "The model also has Japanese and Chinese voices. Teeter Totter leaves them out, because it cannot yet turn those languages into sounds well enough.",
	}
	for _, f := range src.Files {
		file := convert(f, "kokoro-")
		if path.Ext(f.Path) == ".onnx" {
			file.Variants = []string{"full"}
		} else {
			voice, err := kokoroVoice(strings.TrimSuffix(path.Base(f.Path), ".bin"))
			if err != nil {
				return spec, err
			}
			spec.Voices = append(spec.Voices, voice)
		}
		spec.Files = append(spec.Files, file)
	}
	if src.OwnPublished {
		addKokoroSmall(&spec, src.Own)
	}
	sortKokoroVoices(&spec)
	return spec, nil
}

// addKokoroSmall adds the version made by kokoro_small.py.
func addKokoroSmall(spec *core.ModelSpec, own []file) {
	spec.Variants = append(spec.Variants, core.Variant{
		ID: "small", Label: "Small", Help: "A quarter of the download, with nearly the same sound and speed.", PeakMemoryMB: 1030, RTF: 0.75,
	})
	spec.Licence.Attribution += " The small version was made from the ONNX version by Teeter Totter."
	for _, f := range own {
		spec.Files = append(spec.Files, core.File{
			Path: f.Path, Bytes: f.Bytes, SHA256: f.SHA256, Mirror: f.Path, Variants: []string{"small"},
		})
	}
}

// kokoroGrades are the makers' own, from VOICES.md. Spanish and Portuguese have
// none.
var kokoroGrades = map[string]string{
	"af_heart": "A", "af_alloy": "C", "af_aoede": "C+", "af_bella": "A-", "af_jessica": "D", "af_kore": "C+",
	"af_nicole": "B-", "af_nova": "C", "af_river": "D", "af_sarah": "C+", "af_sky": "C-", "am_adam": "F+",
	"am_echo": "D", "am_eric": "D", "am_fenrir": "C+", "am_liam": "D", "am_michael": "C+", "am_onyx": "D",
	"am_puck": "C+", "am_santa": "D-", "bf_alice": "D", "bf_emma": "B-", "bf_isabella": "C", "bf_lily": "D",
	"bm_daniel": "D", "bm_fable": "C", "bm_george": "C", "bm_lewis": "D+", "ff_siwis": "B-", "hf_alpha": "C",
	"hf_beta": "C", "hm_omega": "C", "hm_psi": "C", "if_sara": "C", "im_nicola": "C",
}

var kokoroFeatured = []string{
	"af_heart", "af_bella", "af_nicole", "am_michael", "am_fenrir", "bf_emma", "bm_george",
	"ef_dora", "em_alex", "ff_siwis", "hf_alpha", "hm_omega", "if_sara", "im_nicola", "pf_dora", "pm_alex",
}

// kokoroVoice reads a name such as "bf_emma": British, female, Emma.
func kokoroVoice(id string) (core.Voice, error) {
	language := map[byte]string{
		'a': "en-US", 'b': "en-GB", 'e': "es-ES", 'f': "fr-FR", 'h': "hi-IN", 'i': "it-IT", 'p': "pt-BR",
	}[id[0]]
	gender := map[byte]string{'f': "female", 'm': "male"}[id[1]]
	if language == "" || gender == "" || id[2] != '_' {
		return core.Voice{}, fmt.Errorf("the voice name %q does not follow the pattern", id)
	}
	v := core.Voice{
		ID: id, Name: strings.ToUpper(id[3:4]) + id[4:], Languages: []string{language}, Gender: gender,
		Featured: slices.Contains(kokoroFeatured, id),
	}
	if grade := kokoroGrades[id]; grade != "" {
		v.Quality = map[byte]string{'A': "high", 'B': "high", 'C': "medium", 'D': "low", 'F': "lowest"}[grade[0]]
		v.Description = "The makers grade this voice " + grade + "."
	}
	switch id {
	case "af_nicole":
		v.Description += " Speaks close to a whisper."
	case "ff_siwis":
		v.Description += " Trained on the SIWIS recordings, CC BY 4.0."
	}
	return v, nil
}

// sortKokoroVoices puts the languages in the order of the spec, featured voices
// first, and makes the first voice of each language its default.
func sortKokoroVoices(spec *core.ModelSpec) {
	place := func(v core.Voice) int {
		n := 1000 * slices.IndexFunc(spec.Languages, func(l core.Language) bool { return l.Code == v.Languages[0] })
		if i := slices.Index(kokoroFeatured, v.ID); i >= 0 {
			return n + i
		}
		return n + len(kokoroFeatured)
	}
	slices.SortStableFunc(spec.Voices, func(a, b core.Voice) int { return place(a) - place(b) })
	seen := map[string]bool{}
	for i := range spec.Voices {
		v := &spec.Voices[i]
		v.Default = !seen[v.Languages[0]]
		seen[v.Languages[0]] = true
	}
}
