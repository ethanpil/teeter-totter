package main

import "github.com/ethanpil/teeter-totter/internal/core"

// describe returns everything about Piper that does not depend on the voices.
func describe() core.ModelSpec {
	return core.ModelSpec{
		ID:          "piper",
		Name:        "Piper",
		Engine:      "piper",
		Order:       20,
		Tagline:     "Fast, with the widest choice of voices",
		Description: "Quick on almost any computer. Each voice is a separate download of about 21 to 137 MB. Voices come from many people, so quality and licences differ.",
		Homepage:    "https://github.com/OHF-Voice/piper1-gpl",
		Licence: core.Licence{
			Name:        "Differs per voice",
			URL:         "https://github.com/OHF-Voice/piper1-gpl/blob/main/docs/COMMERCIAL_USE.md",
			Attribution: "Many Piper voices are based on the Hi-Fi Multi-Speaker English TTS Dataset, NVIDIA Corporation, https://www.openslr.org/109/, CC BY 4.0. Each voice's own credits are in the model card saved beside it.",
		},
		SampleRate:      22050,
		DefaultLanguage: "en-US",
		Capabilities:    core.Capabilities{Phonemes: true, Streaming: true},
		Controls:        controls(),
		Tags:            []core.Tag{},
		Tips: []string{
			"Medium voices are the best starting point. High voices take about five times as long.",
			"Every run sounds a little different. Set expressiveness and rhythm variation to 0 to get the same result each time.",
			"Piper has no sound effects such as laughing. Use [pause 1s] for silence.",
			"To fix a word, write it as [word](/phonemes/), for example [tomato](/təmˈɑːtoʊ/).",
			"Writing in capitals does not add emphasis. Commas and full stops do shape the rhythm.",
			"Thorsten Emotional (German) offers eight moods, and VCTK (English) offers 109 speakers.",
		},
		Variants: []core.Variant{{
			ID:           variant,
			Label:        "Standard",
			Help:         "Piper has one version. The quality of each voice decides its size and speed.",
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
			Help: "Higher is faster, and 1 is the normal pace. At 2, speech takes about two thirds of the time.",
			Min:  0.5, Max: 2, Step: 0.05, Default: 1, Unit: "x",
		},
		{
			ID: "sentence_silence", Label: "Pause between sentences", Type: "range",
			Help: "Silence added after each sentence.",
			Min:  0, Max: 2, Step: 0.05, Default: 0.2, Unit: "s",
		},
		{
			ID: "noise_scale", Label: "Expressiveness", Type: "range",
			Help: "How much the sound of the voice varies. 0 is flat and repeatable.",
			Min:  0, Max: 1, Step: 0.01, Default: 0.667,
		},
		{
			// Above about 1.2 the graph sometimes stretches a sentence many times over.
			ID: "noise_w", Label: "Rhythm variation", Type: "range",
			Help: "How much the timing of sounds varies. High values can sound uneven.",
			Min:  0, Max: 1.2, Step: 0.01, Default: 0.8,
		},
		{
			ID: "normalize", Label: "Even out volume", Type: "toggle", Advanced: true,
			Help: "Brings every sentence to the same loudness. Turn it off to keep whispers quiet.",
			Min:  0, Max: 1, Step: 1, Default: 1,
		},
		{
			ID: "volume", Label: "Volume", Type: "range", Advanced: true,
			Help: "Loudness of the saved sound.",
			Min:  0.05, Max: 1, Step: 0.05, Default: 1,
		},
	}
}
