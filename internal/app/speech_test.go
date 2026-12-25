package app

import (
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

// install puts the files a choice needs into the models folder, or skips the test.
func install(t *testing.T, a *App, id string, c core.Choice) *core.ModelSpec {
	t.Helper()
	spec, err := a.catalog.Model(id)
	if err != nil {
		t.Fatal(err)
	}
	from := enginetest.Options(t, spec, c)
	for _, f := range spec.Needed(c) {
		source, err := from.File(f.Path)
		if err != nil {
			t.Fatal(err)
		}
		to := filepath.Join(a.catalog.ModelsDir(), id, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(source, to); err != nil {
			t.Fatal(err)
		}
	}
	return spec
}

// TestRealSpeech goes through the services as the screen does, with real models.
func TestRealSpeech(t *testing.T) {
	const (
		first  = "The old lighthouse stood at the edge of the cliff, and nobody had climbed its stairs for years."
		second = "Every evening the keeper's daughter lit a small lamp, so that the boats could find their way home."
		third  = "Tonight the wind was strong, but the little light did not go out."
	)
	two, three := []string{first + " " + second, third}, []string{first, second, third}
	for _, c := range []struct {
		model  string
		format string
		choice core.Choice
		parts  []string // depends on how much text the model takes at once
	}{
		{"piper", "wav", core.Choice{Variant: "standard", Language: "en-US", Voice: "en_US-lessac-medium"}, two},
		{"kitten", "mp3", core.Choice{Variant: "standard", Language: "en-US", Voice: "grace"}, two},
		{"kokoro", "mp3", core.Choice{Variant: "full", Language: "en-US", Voice: "af_heart"}, two},
		{"supertonic", "wav", core.Choice{Variant: "small", Language: "en", Voice: "F1"}, two},
		{"pocket", "wav", core.Choice{Variant: "light", Language: "en", Voice: "vera"}, three},
		{"phonon", "wav", core.Choice{Variant: "full", Language: "en", Voice: "marlowe"}, three},
		{"chatterbox", "mp3", core.Choice{Variant: "int8", Language: "en", Voice: "caro_davy"}, two},
	} {
		t.Run(c.model, func(t *testing.T) {
			a, shell := newTestApp(t)
			spec := install(t, a, c.model, c.choice)
			if plan, err := a.Models.Plan(c.model, c.choice); err != nil || !plan.Ready {
				t.Fatalf("%+v %v", plan, err)
			}
			m, err := a.Models.Measure(t.Context(), c.model, c.choice)
			if err != nil || m.RTF <= 0 || m.PeakMemory < 10<<20 {
				t.Fatalf("%+v %v", m, err)
			}
			t.Logf("measured %+v", m)
			if st, err := a.Models.Status(spec.ID); err != nil || st.Measured[c.choice.Variant].RTF != m.RTF {
				t.Errorf("the result of the test is not shown: %+v %v", st.Measured, err)
			}

			req := core.SynthRequest{
				Model: c.model, Variant: c.choice.Variant, Language: c.choice.Language, Voice: c.choice.Voice, Format: c.format, Seed: 5,
				Text: first + " " + second + " [pause 1.5s] " + third,
			}
			check, err := a.Synth.Check(req)
			if err != nil || !check.Fits || !check.Measured || check.Sections != len(c.parts) {
				t.Fatalf("%+v %v", check, err)
			}
			if _, err := a.Synth.Generate(req); err != nil {
				t.Fatal(err)
			}
			end := shell.end(t)
			if end.State != core.JobDone {
				t.Fatalf("%s %+v", end.Error, end.Trace)
			}
			clip := *end.Clip
			t.Logf("%d sections, %.1f s of sound in %.1f s (estimate %.1f in %.1f), first sound %.2f s, peak %s",
				len(clip.Sections), clip.Seconds, clip.SpentSecs, check.AudioSecs, check.SpentSecs, end.Trace.FirstSound, core.Size(end.Trace.PeakMemory))
			hear(t, a, clip, c.parts)
			st, err := a.Models.Status(spec.ID)
			if err != nil || !st.Loaded || len(st.Installed) == 0 {
				t.Errorf("%+v %v", st, err)
			}
			// The clip has taught the app a better figure, and every place shows the same one.
			if check, err = a.Synth.Check(req); err != nil || math.Abs(st.Measured[c.choice.Variant].RTF-check.SpentSecs/check.AudioSecs) > 1e-6 {
				t.Errorf("speed %+v, estimate %.2f s for %.2f s of sound, %v", st.Measured, check.SpentSecs, check.AudioSecs, err)
			}

			last := len(clip.Sections) - 1
			if _, err := a.Synth.Redo(clip.ID, last, true); err != nil {
				t.Fatal(err)
			}
			end = shell.end(t)
			if end.State != core.JobDone || end.Clip.URL == clip.URL || end.Clip.Sections[last].Seed == clip.Sections[last].Seed {
				t.Fatalf("redo: %+v %+v", end, end.Clip)
			}
			hear(t, a, *end.Clip, c.parts)
			if err := a.Synth.Unload(); err != nil {
				t.Error(err)
			}
			if err := a.Models.Remove(c.model, core.Choice{}); err != nil {
				t.Error(err)
			}
			if plan, err := a.Models.Plan(c.model, c.choice); err != nil || plan.Ready && c.model != "kitten" { // English Kitten ships with the app
				t.Errorf("still there after Remove: %+v %v", plan, err)
			}
		})
	}
}

// hear fetches a clip as the page does, checks where its sections are, and has
// each of them transcribed. (Whisper sometimes repeats itself after a long pause.)
func hear(t *testing.T, a *App, clip core.Clip, parts []string) {
	t.Helper()
	w := httptest.NewRecorder()
	a.Media(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest("GET", clip.URL, nil))
	if w.Code != http.StatusOK || int64(w.Body.Len()) != clip.Bytes {
		t.Fatalf("%s: %d, %d bytes of %d", clip.URL, w.Code, w.Body.Len(), clip.Bytes)
	}
	path := filepath.Join(t.TempDir(), "clip"+filepath.Ext(clip.Name))
	write(t, path, w.Body.String())
	heard, err := sound.Load(path, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	silentGaps(t, clip, heard)
	if os.Getenv("TT_ASR") == "" {
		return
	}
	for i, s := range clip.Sections {
		pcm := cut(heard, s.Start, s.Start+s.Seconds)
		if errors := enginetest.WordErrors(t, pcm, heard.SampleRate, parts[i], "en"); errors > 0.12 {
			t.Errorf("section %d: %.0f %% of the words are wrong", i, errors*100)
		}
	}
}

func cut(c sound.Clip, from, to float64) []float32 {
	rate := float64(c.SampleRate)
	return c.PCM[int(from*rate):min(len(c.PCM), int(to*rate))]
}

// silentGaps checks that the sections are where the clip says, by looking for
// silence between them and sound inside them.
func silentGaps(t *testing.T, clip core.Clip, heard sound.Clip) {
	t.Helper()
	for i, s := range clip.Sections {
		if level := sound.RMS(cut(heard, s.Start, s.Start+s.Seconds)); level < 0.01 {
			t.Errorf("section %d: level %.4f", i, level)
		}
		if i == len(clip.Sections)-1 {
			break
		}
		gap := cut(heard, s.Start+s.Seconds+0.03, clip.Sections[i+1].Start-0.03) // MP3 smears a little
		if level := sound.Peak(gap); len(gap) == 0 || level > 0.01 {
			t.Errorf("gap after section %d: %d samples, peak %.4f", i, len(gap), level)
		}
		t.Logf("section %d: %.2f to %.2f s, then %.2f s of silence", i, s.Start, s.Start+s.Seconds, clip.Sections[i+1].Start-s.Start-s.Seconds)
	}
}
