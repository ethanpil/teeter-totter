package app

import (
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// TestRealCompare lets real models speak the same sentence.
func TestRealCompare(t *testing.T) {
	const said = "That was a damn good fucking joke, you lucky bastard. Holy shit, I laughed my ass off."
	a, shell := newTestApp(t)
	request := func(model string, c core.Choice) core.SynthRequest {
		return core.SynthRequest{Model: model, Variant: c.Variant, Language: c.Language, Voice: c.Voice, Text: said, Format: "wav", Tidy: true, Seed: 5}
	}
	choices := []core.CompareChoice{
		{Place: 1, Request: request("kokoro", core.Choice{Variant: "full", Language: "en-US", Voice: "af_heart"})},
		{Place: 2, Request: request("strict", core.Choice{Variant: "standard", Language: "en-US", Voice: "v"})}, // not downloaded
		{Place: 3, Request: request("piper", core.Choice{Variant: "standard", Language: "en-US", Voice: "en_US-lessac-medium"})},
		{Place: 4, Request: request("supertonic", core.Choice{Variant: "small", Language: "en", Voice: "F1"})},
	}
	for _, c := range choices {
		if r := c.Request; r.Model != "strict" {
			install(t, a, r.Model, core.Choice{Variant: r.Variant, Language: r.Language, Voice: r.Voice})
		}
	}
	for _, c := range choices {
		look, err := a.Synth.Outlook(t.Context(), c.Request)
		want := core.Trouble("")
		if c.Place == 2 {
			want = core.TroubleDownload
		}
		if err != nil || look.Trouble != want || !strings.Contains(look.Sent, "fucking joke, you lucky bastard. Holy shit") {
			t.Fatalf("%+v %v", look, err)
		}
	}

	group, err := a.Synth.Compare("", choices)
	if err != nil {
		t.Fatal(err)
	}
	peaks := map[int]int64{}
	for range choices {
		u := shell.end(t)
		if u.Place == 2 {
			if u.State != core.JobFailed || u.Error == "" {
				t.Errorf("%+v", u)
			}
			continue
		}
		if u.State != core.JobDone || u.Clip.Group != group || u.Clip.Place != u.Place {
			t.Fatalf("%+v", u)
		}
		c := *u.Clip
		peaks[c.Place] = c.PeakMemory
		lufs, err := a.History.Loudness(c.ID)
		if err != nil || lufs < -40 || lufs > -5 {
			t.Error(lufs, err)
		}
		t.Logf("%s: %.1f s of speech in %.1f s, %s, %.1f LUFS", c.ModelName, c.Seconds, c.SpentSecs, core.Size(c.PeakMemory), lufs)
		hear(t, a, c, []string{said})
	}
	if peaks[3] >= peaks[1] {
		t.Errorf("Piper after Kokoro: %s, as if Kokoro (%s) was still there", core.Size(peaks[3]), core.Size(peaks[1]))
	}
}
