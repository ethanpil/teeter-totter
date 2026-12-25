package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const (
	full    = "full"
	compact = "compact"
)

// characters are those that the model reads: the Latin ones among its tokens,
// and a colon and a slash, which it knows from times and dates.
const characters = "!\"$%&'*,-./:0123456789?ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz¿àáâãäåçèéêíñóôöøúüăđıłşšžư–।"

// describe returns everything about Phonon except its files.
func describe() core.ModelSpec {
	return core.ModelSpec{
		ID:          "phonon",
		Name:        "Phonon 31M",
		Engine:      "phonon",
		Order:       60,
		Tagline:     "Speaks almost at once",
		Description: "A very small English model that speaks clearly and with feeling, even on modest computers. 42 voices, among them a pirate and a dragon.",
		Homepage:    "https://huggingface.co/gradium/phonon-31m-en",
		Licence: core.Licence{
			Name: "Apache 2.0", URL: "https://www.apache.org/licenses/LICENSE-2.0",
			Attribution: "Phonon and its voices by Gradium. ONNX version by onnx-community, stored in fewer bits by Teeter Totter. Builds on Pocket TTS and Mimi by Kyutai.",
		},
		SampleRate: 24000, PreferMirror: true,
		Threads:         1, // 2 save a tenth of the time, for a sixth more work
		Languages:       []core.Language{{Code: "en", Name: "English"}},
		DefaultLanguage: "en",
		Capabilities:    core.Capabilities{Blend: true, Seed: true, Streaming: true},
		Controls:        controls(),
		Tags:            []core.Tag{},
		Tips: []string{
			"This model speaks English only. Text in other languages comes out as nonsense.",
			"Every result is a little different. If a word sounds wrong, make that part again.",
			"Commas and full stops make pauses. Capital letters made no difference in our tests.",
			"Sound tags such as [laugh] do not work with this model, so the app leaves them out.",
			"For the mood, choose another voice: each one has a manner of its own.",
			"It cannot copy a voice from a recording, because the makers have not published that part.",
		},
		Variants: []core.Variant{ // measured with 1 thread on 3000 characters
			{ID: full, Label: "Full", Help: "The makers' model, with almost no loss when it was made smaller.", PeakMemoryMB: 500, RTF: 0.27, Recommended: true},
			{ID: compact, Label: "Compact", Help: "A smaller download that needs less memory and is faster. In our measurements the sound differs a little.", PeakMemoryMB: 370, RTF: 0.18},
		},
		Voices:  voices(),
		Chunk:   core.Chunk{Target: 170, Max: 300, Gap: 0.2},
		Options: map[string]any{"characters": characters},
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
	speed := slider("speed", "Speed", "How fast it speaks. This model cannot go slower or faster than the ends of the slider.", 0.85, 1.35, 0.05, 1, "x")
	speed.Shared = "speed"
	tail := core.Control{
		ID: "tail", Label: "Sound after the last word", Type: "select", Default: -1,
		Help:    "How long the model goes on after it has found the end. Try more if last words are cut off.",
		Options: []core.Option{{Value: -1, Label: "Automatic"}, {Value: 0, Label: "None"}},
	}
	for _, frames := range []float64{1, 2, 3, 5, 7, 10} {
		tail.Options = append(tail.Options, core.Option{Value: frames, Label: fmt.Sprintf("%.2f seconds", frames*0.08)})
	}
	return []core.Control{
		speed,
		slider("temperature", "Variety", "Low values sound even, and high values more varied. 0 gives the same sound every time.", 0, 1, 0.05, 0.3, ""),
		toggle("normalize", "Write out numbers and symbols", "Turns numbers, dates, prices and addresses into words with the rules of the makers. Without it, the model gets them as you typed them. It often manages, but may skip a symbol."),
		slider("section_silence", "Pause between parts", "Silence between the parts that a long text is divided into.", 0, 2, 0.05, 0.2, "s"),
		advanced(tail),
		advanced(slider("end_later", "Stop later", "How sure the model must be that it has finished. It nearly always is, so small changes do nothing. Far below 0 it can stop too early, and at 5 it may not stop by itself.", -10, 5, 1, 0, "")),
		advanced(slider("length_limit", "Length limit", "The model is stopped if it speaks much longer than the text should take. Raise this if slow speech is cut off.", 0.5, 3, 0.25, 1, "x")),
		advanced(slider("part_length", "Longest group", "Short sentences are spoken together, up to this many word pieces. The makers use 50. Try fewer if words go missing.", 10, 200, 10, 50, "pieces")),
		advanced(slider("noise_limit", "Limit surprises", "Leaves out the most extreme random values, for a steadier sound. 0 turns it off, as the makers do.", 0, 3, 0.1, 0, "")),
		advanced(toggle("prepare", "Tidy each part", "Starts every part with a capital letter and ends it with a full stop, the way the model learned it.")),
		advanced(toggle("fade_in", "Soft start", "Fades in the first 20 thousandths of a second, because the model begins with a click.")),
	}
}

// addFiles adds the files of the makers and those that we converted. The voices
// are small, and all of them are needed for mixing.
func addFiles(spec *core.ModelSpec, src list) error {
	spec.Sources = map[string]core.Source{"model": src.Model.Source, "voices": src.Voices.Source}
	add := func(f file, source, path string, variants ...string) {
		entry := core.File{
			Path: path, Bytes: f.Bytes, SHA256: f.SHA256, Source: source,
			Mirror:   spec.ID + "-" + strings.ReplaceAll(strings.TrimPrefix(path, "voices/"), "/", "-"),
			Variants: variants,
		}
		if source != "" && path != f.Path {
			entry.Remote = f.Path
		}
		spec.Files = append(spec.Files, entry)
	}
	for _, f := range src.Converted {
		switch {
		case strings.HasPrefix(f.Path, "mimi_decoder"):
			add(f, "", f.Path)
		case strings.HasSuffix(f.Path, "_int8rr.onnx"):
			add(f, "", f.Path, compact)
		default:
			add(f, "", f.Path, full)
		}
	}
	for _, f := range src.Model.Files {
		add(f, "model", f.Path)
	}
	for _, v := range voiceList {
		path := "voices/" + v.remote + ".bin"
		i := slices.IndexFunc(src.Voices.Files, func(f file) bool { return f.Path == path })
		if i < 0 {
			return fmt.Errorf("there is no file for the voice %s", v.name)
		}
		add(src.Voices.Files[i], "voices", "voices/"+v.id()+".bin")
	}
	if len(src.Voices.Files) != len(voiceList) {
		return fmt.Errorf("%d files for %d voices", len(src.Voices.Files), len(voiceList))
	}
	return nil
}
