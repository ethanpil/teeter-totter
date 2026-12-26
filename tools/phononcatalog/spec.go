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
		Tagline:     "Fast · English only · Voice blending",
		Description: "Fast · English only · Voice blending",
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
		Variants: []core.Variant{ // measured with 1 thread on 3000 characters
			{ID: full, Label: "Full", PeakMemoryMB: 500, RTF: 0.27, Recommended: true},
			{ID: compact, Label: "Small", PeakMemoryMB: 370, RTF: 0.18},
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
	speed := slider("speed", "Speed", "", 0.85, 1.35, 0.05, 1, "x")
	speed.Shared = "speed"
	tail := core.Control{
		ID: "tail", Label: "Extra ending", Type: "select", Default: -1,
		Help:    "Raise it if last words are cut off",
		Options: []core.Option{{Value: -1, Label: "Automatic"}, {Value: 0, Label: "None"}},
	}
	for _, frames := range []float64{1, 2, 3, 5, 7, 10} {
		tail.Options = append(tail.Options, core.Option{Value: frames, Label: fmt.Sprintf("%.2f s", frames*0.08)})
	}
	return []core.Control{
		speed,
		slider("temperature", "Variety", "How much results differ", 0, 1, 0.05, 0.3, ""),
		toggle("normalize", "Write out numbers", ""),
		slider("section_silence", "Pause between parts", "", 0, 2, 0.05, 0.2, "s"),
		advanced(tail),
		advanced(slider("end_later", "Stop later", "Below 0 stops sooner, above 0 later", -10, 5, 1, 0, "")),
		advanced(slider("length_limit", "Length limit", "Raise it if slow speech is cut off", 0.5, 3, 0.25, 1, "x")),
		advanced(slider("part_length", "Longest part", "Lower it if words go missing", 10, 200, 10, 50, "tokens")),
		advanced(slider("noise_limit", "Randomness limit", "0 turns it off", 0, 3, 0.1, 0, "")),
		advanced(toggle("prepare", "Prepare text", "Adapts punctuation to the model")),
		advanced(toggle("fade_in", "Soft start", "")),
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
