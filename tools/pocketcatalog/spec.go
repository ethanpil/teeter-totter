package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const (
	standard = "standard"
	light    = "light"
	tiny     = "tiny"

	english = "en"
)

// describe returns everything about Pocket TTS except its files.
func describe() core.ModelSpec {
	spec := core.ModelSpec{
		ID:          "pocket",
		Name:        "Pocket TTS",
		Engine:      "pocket",
		Order:       50,
		Tagline:     "Speaks with your own voice",
		Description: "Natural speech in seven languages that starts quickly. It can copy a voice from a short recording.",
		Homepage:    "https://huggingface.co/kyutai/pocket-tts",
		Licence: core.Licence{
			Name: "CC BY 4.0", URL: "https://creativecommons.org/licenses/by/4.0/",
			Attribution: "Pocket TTS by Kyutai. Converted to ONNX and compressed by btxev3. Voices: Alba MacKenna, the VCTK corpus (CSTR, University of Edinburgh), " +
				"the CML-TTS dataset, Mozilla Common Voice, Voice-Zero (LibriVox) and recordings published by Kyutai.",
		},
		SampleRate: 24000, PreferMirror: true,
		DefaultLanguage: english,
		Capabilities:    core.Capabilities{Cloning: true, Blend: true, Seed: true, Streaming: true},
		Controls:        controls(),
		Tags:            []core.Tag{},
		Tips: []string{
			"To use your own voice, record 10 to 30 seconds in a quiet room. The copy keeps the tone and the sound of the recording.",
			"Every result is a little different. If a word sounds wrong, make that part again.",
			"There is no speed control. Record a voice that speaks at the pace you want.",
			"Sound tags such as [laugh] do not work with this model, so the app leaves them out.",
			"The makers ask you to copy a voice only when its owner has clearly agreed, and never to deceive anybody with it.",
			"The voices were recorded in the language named in their description, and may keep an accent in the others.",
		},
		Variants: variants(),
		Voices:   voices(),
		Chunk:    core.Chunk{Target: 170, Max: 300, Gap: 0.2},
		Options:  map[string]any{"spellNumbers": true, "characters": map[string]string{}},
	}
	for _, b := range bundles {
		if b.variant == standard {
			spec.Languages = append(spec.Languages, core.Language{Code: b.language, Name: b.name, Voice: b.voice})
			spec.Options["characters"].(map[string]string)[b.language] = b.characters
		}
	}
	return spec
}

// bundle is one folder of the repository.
type bundle struct {
	folder, variant, language string

	name       string // of the language
	voice      string // to start with, when it is not the usual one
	characters string // that the tokenizer knows, and those that are replaced
}

// quotes are left out or replaced before the model sees a text.
const quotes = "\"“”„«»’‘'()[]"

var bundles = []bundle{
	{"english_2026-10", standard, english, "English", "", "!\"$%&'*,-.0123456789:;?ABCDEFGHIJKLMNOPQRSTUVWXYZ_abcdefghijklmnopqrstuvwxyz¿àáâãäåçèéêíñóôöøúüăđěıšž–—’‘" +
		"άέίαγεηικλμνοπρςστυό" + "абвгдежзийклмнопрстухчшыьюяі" + "אבגדהוזחטיכלםמןנסעפצקרשת" + "ءآأإئابةتثجحخدذرزسشصضطعغفقكلمنهوىيپچکگںھہیے" +
		"ंकगजतदनपबमयरलवसहािीेैो्" + "বกคงดตทนบมยรลวอัาิีเ่้" + "。我是的"},
	{"french", standard, "fr", "French", "estelle", quotes + ",-.:;–?ABCDEFGHIJLMNOPQRSTUVabcdefghijklmnopqrstuvxyzÀÉàâçèéêîôùûœ"},
	{"german", standard, "de", "German", "", quotes + "!,.:;–—?ABCDEFGHIJKLMNOPRSTUVWZabcdefghijklmnoprstuvwxyzßäöü"},
	{"spanish", standard, "es", "Spanish", "lola", strings.ReplaceAll(quotes, "'", "") + "!¡¿,-.:;–—ABCDEFGHIJLMNOPQRSTUVYabcdefghijlmnopqrstuvxyzáéíñóú"},
	{"italian", standard, "it", "Italian", "giovanni", quotes + "!,-.:;–—?ABCDEFGILMNOPQRSTUVabcdefghijlmnopqrstuvzÈàèéìíòùú"},
	{"portuguese", standard, "pt", "Portuguese", "", quotes + "!,-.:;–—?ABCDEFGHIJLMNOPQRSTUVabcdefghijlmnopqrstuvxzÉàáâãçéêíóôõú"},
	{"dutch", standard, "nl", "Dutch", "daan", quotes + "!,-.:;–?ABCDEFGHIJKLMNOPRSTUVWZabcdefghijklmnoprstuvwyzéêë"},
	{folder: "english_18m_refl_2026-10", variant: light, language: english},
	{folder: "english_7m_refl_2026-10", variant: tiny, language: english},
}

func variants() []core.Variant {
	// The memory is the most that 3000 characters needed with 2 threads, including
	// taking in a recording. A ready-made voice needs up to 300 MB less.
	return []core.Variant{
		{ID: standard, Label: "Standard", Help: "The makers' full model, compressed. The only one for languages other than English.", PeakMemoryMB: 700, RTF: 0.35, Recommended: true},
		{ID: light, Label: "Light", Help: "English only. A quarter of the download, and about twice as fast.", PeakMemoryMB: 500, RTF: 0.18, Languages: []string{english}},
		{ID: tiny, Label: "Very light", Help: "English only. For old computers.", PeakMemoryMB: 400, RTF: 0.12, Languages: []string{english}},
	}
}

func controls() []core.Control {
	advanced := func(c core.Control) core.Control { c.Advanced = true; return c }
	slider := func(id, label, help string, least, most, step, usual float64, unit string) core.Control {
		return core.Control{ID: id, Label: label, Help: help, Type: "range", Min: least, Max: most, Step: step, Default: usual, Unit: unit}
	}
	toggle := func(id, label, help string) core.Control {
		return core.Control{ID: id, Label: label, Help: help, Type: "toggle", Min: 0, Max: 1, Step: 1, Default: 1}
	}
	tail := core.Control{
		ID: "tail", Label: "Sound after the last word", Type: "select", Default: -1,
		Help:    "How long the model goes on after it has found the end. Try more if last words are cut off.",
		Options: []core.Option{{Value: -1, Label: "Automatic"}, {Value: 0, Label: "None"}},
	}
	for _, frames := range []float64{1, 2, 3, 5, 7, 10} {
		tail.Options = append(tail.Options, core.Option{Value: frames, Label: fmt.Sprintf("%.2f seconds", frames*0.08)})
	}
	return []core.Control{
		slider("temperature", "Variety", "Low values sound even and a little quieter, and high values more varied. 0 gives the same sound every time.", 0, 1, 0.05, 0.3, ""),
		slider("section_silence", "Pause between parts", "Silence between the parts that a long text is divided into.", 0, 2, 0.05, 0.2, "s"),
		advanced(slider("steps", "Steps", "How often each bit of sound is refined. More is slower and rarely makes a difference. The light versions ignore it.", 1, 8, 1, 1, "")),
		advanced(tail),
		advanced(slider("end_later", "Stop later", "Below 0 the model stops sooner, and above 0 it goes on longer. Try 1 or 2 if endings are missing.", -3, 3, 0.5, 0, "")),
		advanced(slider("shortest", "Shortest speech", "The model may not stop before this. It helps with single words.", 0, 4, 0.08, 0.48, "s")),
		advanced(slider("length_limit", "Length limit", "The model is stopped if it speaks much longer than the text should take. Raise this if slow speech is cut off.", 0.5, 3, 0.25, 1, "x")),
		advanced(slider("part_length", "Longest part", "Longer text is divided into parts of at most this many word pieces. The makers use 50. Try fewer if words go missing.", 10, 100, 5, 50, "pieces")),
		advanced(slider("noise_limit", "Limit surprises", "Leaves out the most extreme random values, for a steadier sound. 0 turns it off, as the makers do.", 0, 3, 0.1, 0, "")),
		advanced(toggle("prepare", "Prepare the text", "Writes quotation marks, dashes and capitals the way the model learned them, and ends with a full stop.")),
		advanced(toggle("fade_in", "Soft start", "Fades in the first 5 thousandths of a second, because the model can begin with a click.")),
		advanced(slider("clone_seconds", "Recording to use", "For your own voices: how much of the recording the model listens to. 20 can sound a little closer than 10, but takes longer.", 5, 30, 1, 10, "s")),
		advanced(toggle("clone_tidy", "Tidy the recording's end", "For your own voices: ends the recording after its last word. Without it, parts can begin with noise.")),
	}
}

// voices are the recordings with a clear licence that allows any use. Kyutai's
// own voices cosette, jean, juergen and rafael are not among them.
func voices() []core.Voice {
	const free, credit = "CC0 1.0", "" // credit: the licence of the model
	var out []core.Voice
	for _, v := range []struct {
		id, gender, speaks, tone, licence string
	}{ // the makers do not list the genders; the names, another app's list and the pitch agree
		// the tone is from the pitch that we measured: low is below 110 Hz, high above 165 Hz
		{"alba", "female", "English", "medium", credit},
		{"anna", "female", "English", "high", credit},
		{"azelma", "female", "English", "high", credit},
		{"bill_boerst", "male", "English", "medium", free},
		{"caro_davy", "female", "English", "high", free},
		{"charles", "male", "English", "low", credit},
		{"daan", "male", "Dutch", "low", credit},
		{"eponine", "female", "English", "medium", credit},
		{"estelle", "female", "French", "high", free},
		{"eve", "female", "English", "high", credit},
		{"fantine", "female", "English", "high", credit},
		{"george", "male", "English", "medium", credit},
		{"giovanni", "male", "Italian", "medium", free},
		{"jane", "female", "English", "high", credit},
		{"javert", "male", "English", "low", free},
		{"lola", "female", "Spanish", "high", free},
		{"marius", "male", "English", "low", free},
		{"mary", "female", "English", "high", credit},
		{"michael", "male", "English", "low", credit},
		{"paul", "male", "English", "medium", credit},
		{"peter_yearsley", "male", "English", "low", free},
		{"stuart_bell", "male", "English", "medium", free},
		{"vera", "female", "English", "high", credit},
	} {
		voice := core.Voice{
			ID: v.id, Name: title(v.id), Gender: v.gender, Licence: v.licence,
			Description: fmt.Sprintf("Recorded in %s, %s pitch", v.speaks, v.tone),
			Default:     v.id == "alba",
			Featured:    slices.Contains([]string{"alba", "charles", "vera", "estelle", "giovanni", "lola", "daan"}, v.id),
		}
		if v.licence == free {
			voice.LicenceURL = "https://creativecommons.org/publicdomain/zero/1.0/"
		}
		out = append(out, voice)
	}
	return out
}

func title(id string) string {
	words := strings.Split(id, "_")
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// addFiles adds the files of every bundle. The English bundles share some, which
// are listed once.
func addFiles(spec *core.ModelSpec, src repository) error {
	spec.Sources = map[string]core.Source{"hf": {Repo: src.Repo, Revision: src.Revision}}
	seen := map[string]int{}
	for _, f := range src.Files {
		folder, name, _ := strings.Cut(f.Path, "/")
		i := slices.IndexFunc(bundles, func(b bundle) bool { return b.folder == folder })
		if i < 0 {
			return fmt.Errorf("%s belongs to no language", f.Path)
		}
		if voice, ok := strings.CutPrefix(name, "voices/"); ok && spec.Voice(strings.TrimSuffix(voice, ".bin")) == nil {
			return fmt.Errorf("%s belongs to no voice", f.Path)
		}
		b := bundles[i]
		key := b.language + "/" + name + "/" + f.SHA256
		if at, ok := seen[key]; ok {
			spec.Files[at].Variants = append(spec.Files[at].Variants, b.variant)
			continue
		}
		seen[key] = len(spec.Files)
		spec.Files = append(spec.Files, core.File{
			Path: f.Path, Bytes: f.Bytes, SHA256: f.SHA256, Source: "hf",
			Mirror:   "pocket-" + strings.ReplaceAll(f.Path, "/", "-"),
			Variants: []string{b.variant}, Languages: []string{b.language},
			Cloning: strings.HasPrefix(name, "mimi_encoder"),
		})
	}
	return nil
}
