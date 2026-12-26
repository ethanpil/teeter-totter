package main

import "github.com/ethanpil/teeter-totter/internal/core"

// describe returns everything about Piper that does not depend on the voices.
func describe() core.ModelSpec {
	return core.ModelSpec{
		ID:          "piper",
		Name:        "Piper",
		Engine:      "piper",
		Order:       20,
		Tagline:     "Fast · 21–137 MB per voice",
		Description: "Fast · 21–137 MB per voice",
		Homepage:    "https://github.com/OHF-Voice/piper1-gpl",
		Licence: core.Licence{
			Name:        "Licence per voice",
			URL:         "https://github.com/OHF-Voice/piper1-gpl/blob/main/docs/COMMERCIAL_USE.md",
			Attribution: "Many Piper voices are based on the Hi-Fi Multi-Speaker English TTS Dataset, NVIDIA Corporation, https://www.openslr.org/109/, CC BY 4.0. Each voice's own credits are in the model card saved beside it.",
		},
		SampleRate:      22050,
		DefaultLanguage: "en-US",
		Capabilities:    core.Capabilities{Phonemes: true, Streaming: true},
		Controls:        controls(),
		Tags:            []core.Tag{},
		Variants: []core.Variant{{
			ID:           variant,
			Label:        "Standard",
			PeakMemoryMB: 350,
			RTF:          0.14,
			Recommended:  true,
		}},
		Chunk: core.Chunk{Target: 300, Max: 400, Gap: 0.2},
	}
}

func controls() []core.Control {
	return []core.Control{
		{
			ID: "speed", Label: "Speed", Type: "range", Shared: "speed",
			Min: 0.5, Max: 2, Step: 0.05, Default: 1, Unit: "x",
		},
		{
			ID: "sentence_silence", Label: "Pause between sentences", Type: "range",
			Min: 0, Max: 2, Step: 0.05, Default: 0.2, Unit: "s",
		},
		{
			ID: "noise_scale", Label: "Variety", Type: "range",
			Help: "How much results differ",
			Min:  0, Max: 1, Step: 0.01, Default: 0.667,
		},
		{
			// Above about 1.2 the graph sometimes stretches a sentence many times over.
			ID: "noise_w", Label: "Rhythm variety", Type: "range",
			Min: 0, Max: 1.2, Step: 0.01, Default: 0.8,
		},
		{
			ID: "normalize", Label: "Even out volume", Type: "toggle", Advanced: true,
			Min: 0, Max: 1, Step: 1, Default: 1,
		},
		{
			ID: "volume", Label: "Volume", Type: "range", Advanced: true,
			Min: 0.05, Max: 1, Step: 0.05, Default: 1,
		},
	}
}
