package chatterbox

import (
	"context"
	"errors"
	"math"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

const (
	sentence     = "The old lighthouse keeper walked slowly down to the harbour, and waited for the evening train."
	longSentence = sentence + " Nobody had thought to bring an umbrella, so the whole family stood under the big tree."
	rude         = "That was a damn good fucking joke, you lucky bastard. Holy shit, I laughed my ass off."
)

func load8(t *testing.T) (*core.ModelSpec, core.Choice, *engine) {
	t.Helper()
	spec := enginetest.Spec(t, "chatterbox")
	choice := core.Choice{Variant: "int8", Language: "en", Voice: "caro_davy"}
	return spec, choice, enginetest.Load(t, spec, choice).(*engine)
}

// TestReference compares with a program in Python that always takes the likeliest
// number. Compressed models differ a little between processors, so only the first
// numbers have to be the same.
func TestReference(t *testing.T) {
	_, _, e := load8(t)
	for _, c := range readJSON[struct {
		Cases []struct {
			Voice, Text string
			Speech      []int64
			RMS         float64
		}
	}](t, "testdata/speech.json").Cases {
		v, err := builtIn(c.Voice)
		if err != nil {
			t.Fatal(err)
		}
		got := likeliest(t, e.model, v, e.model.tokenizer.read(c.Text, true))
		same := 0
		for same < min(len(got), len(c.Speech)) && got[same] == c.Speech[same] {
			same++
		}
		t.Logf("%s: the first %d of %d numbers are the same", c.Voice, same, len(c.Speech))
		if same < 10 || math.Abs(float64(len(got)-len(c.Speech))) > 10 {
			t.Errorf("%s: got %v, want %v", c.Voice, got, c.Speech)
		}
		pcm, err := e.model.decode(t.Context(), v, c.Speech, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := sound.RMS(pcm); math.Abs(got/c.RMS-1) > 0.15 {
			t.Errorf("%s: rms %v, want about %v", c.Voice, got, c.RMS)
		}
	}
}

// likeliest writes speech without chance.
func likeliest(t *testing.T, m *model, v voice, words text) []int64 {
	t.Helper()
	if err := m.hear(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	if err := m.written.CopyFrom(m.heard); err != nil {
		t.Fatal(err)
	}
	l := settings{shortest: 1, longest: 1}.limits(words)
	ids := append(slices.Clone(words.ids), endOfText)
	var speech []int64
	for len(speech) < l.most {
		rows, err := m.embed(t.Context(), ids...)
		if err != nil {
			t.Fatal(err)
		}
		if err := m.step(t.Context(), m.written, rows); err != nil {
			t.Fatal(err)
		}
		best, id := math.Inf(-1), 0
		for i, score := range m.scores {
			s := float64(score)
			switch {
			case i == endOfSpeech && len(speech) < l.least:
				continue
			case !slices.Contains(speech, int64(i)) && (i != startOfSpeech || len(speech) > 0):
			case s < 0:
				s *= 1.2
			default:
				s /= 1.2
			}
			if s > best {
				best, id = s, i
			}
		}
		if id == endOfSpeech {
			return speech
		}
		speech = append(speech, int64(id))
		ids = []int64{int64(id)}
	}
	t.Error("no end")
	return speech
}

func TestSpeech(t *testing.T) {
	spec := enginetest.Spec(t, "chatterbox")
	for _, variant := range spec.Variants {
		t.Run(variant.ID, func(t *testing.T) {
			choice := core.Choice{Variant: variant.ID, Language: "en"}
			e := enginetest.Load(t, spec, choice)
			for i, v := range spec.Voices {
				if i > 0 && !variant.Recommended {
					break // it is slow, and the voices are the same
				}
				t.Run(v.ID, func(t *testing.T) {
					choice.Voice = v.ID
					pcm, trace := enginetest.Speak(t, e, enginetest.Input(spec, choice, rude))
					if len(trace.Notes) > 0 || trace.Sent != rude {
						t.Errorf("sent %q, notes %q", trace.Sent, trace.Notes)
					}
					if wrong := enginetest.WordErrors(t, pcm, sampleRate, rude, "en"); wrong > 0.2 {
						t.Errorf("%.0f %% of the words are wrong", 100*wrong)
					}
				})
			}
		})
	}
}

func TestStops(t *testing.T) {
	spec, choice, e := load8(t)
	enginetest.Stops(t, e, enginetest.Input(spec, choice, longSentence))
}

// TestStopsWhileLoading cancels at several moments of the seconds that it takes.
func TestStopsWhileLoading(t *testing.T) {
	spec := enginetest.Spec(t, "chatterbox")
	o := enginetest.Options(t, spec, core.Choice{Variant: "int8", Language: "en"})
	for _, after := range []time.Duration{0, 200 * time.Millisecond, time.Second, 2 * time.Second} {
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(after, cancel)
		began := time.Now()
		_, err := open(ctx, o)
		if late := time.Since(began) - after; !errors.Is(err, context.Canceled) || late > time.Second {
			t.Errorf("cancelled after %v: %v, %v later", after, err, late)
		}
	}
	e, err := open(t.Context(), o)
	if err != nil {
		t.Fatal("after cancelled ones: ", err)
	}
	if err := e.Close(); err != nil {
		t.Error(err)
	}
}

// TestStopsInDecoder cancels in the one long run at the end.
func TestStopsInDecoder(t *testing.T) {
	_, _, e := load8(t)
	v, err := builtIn("resemble")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(300*time.Millisecond, cancel)
	began := time.Now()
	_, err = e.model.decode(ctx, v, slices.Repeat([]int64{silence, 1}, 200), false)
	if spent := time.Since(began); !errors.Is(err, context.Canceled) || spent > 1300*time.Millisecond {
		t.Errorf("%v after %v", err, spent)
	}
}

func TestSettings(t *testing.T) {
	spec, choice, e := load8(t)
	speak := func(text string, change map[string]float64) ([]float32, core.Trace) {
		in := enginetest.Input(spec, choice, text)
		in.Seed = 3
		for id, v := range change {
			in.Settings[id] = v
		}
		return enginetest.Speak(t, e, in)
	}
	const text = "Come here at once."
	usual, _ := speak(text, nil)
	if again, _ := speak(text, nil); len(again) != len(usual) {
		t.Errorf("the same seed gives %d and %d samples", len(usual), len(again))
	}
	if faster, _ := speak(text, map[string]float64{"faster": 1}); len(faster) != len(usual) || slices.Equal(faster, usual) {
		t.Errorf("faster decoding gives %d samples, want %d others", len(faster), len(usual))
	}
	least, _ := speak(text, map[string]float64{"shortest": 1.5})
	want := 1.5*leastPerLetter*float64(len(text)-1) + endSilences
	if len(least) < int(want-1)*sampleRate/tokenRate {
		t.Errorf("%d samples, want %.0f numbers of speech", len(least), want)
	}
	if _, trace := speak(text, map[string]float64{"shortest": 0, "length_limit": 0.1}); !trace.Incomplete || len(trace.Notes) != 1 || !strings.Contains(trace.Notes[0], "did not find the end") {
		t.Errorf("stopped speech has the notes %q", trace.Notes)
	}
	for _, change := range []map[string]float64{{"temperature": 0.4}, {"temperature": 1.2}, {"top_k": 1}, {"top_p": 0.5}, {"repetition_penalty": 1.5}} {
		if other, _ := speak(text, change); len(other) == 0 {
			t.Errorf("%v: no sound", change)
		}
	}
	if _, trace := speak("well: yes", map[string]float64{"prepare": 0}); trace.Sent != "well: yes" {
		t.Errorf("sent %q", trace.Sent)
	}
}

// TestLittleVariety has the model speak with settings that made it repeat silence
// after the first sentence until it was stopped.
func TestLittleVariety(t *testing.T) {
	const text = "The old lighthouse keeper climbed the stairs every evening. He lit the lamp and watched the ships go by."
	spec, choice, e := load8(t)
	for _, change := range []map[string]float64{{"temperature": 0.4}, {"top_k": 1}, {"top_p": 0.5}} {
		in := enginetest.Input(spec, choice, text)
		in.Seed = 1
		for id, v := range change {
			in.Settings[id] = v
		}
		pcm, trace := enginetest.Speak(t, e, in)
		if trace.Incomplete {
			t.Errorf("%v: notes %q", change, trace.Notes)
		}
		if wrong := enginetest.WordErrors(t, pcm, sampleRate, text, "en"); wrong > 0.2 {
			t.Errorf("%v: %.0f %% of the words are wrong", change, 100*wrong)
		}
	}
}

// TestTags checks that a tag adds sound, and that nothing after it goes missing.
func TestTags(t *testing.T) {
	spec, choice, e := load8(t)
	in := enginetest.Input(spec, choice, "Not again. [groan] I have to do the whole thing from the start.")
	pcm, trace := enginetest.Speak(t, e, in)
	if len(trace.Notes) > 0 {
		t.Errorf("notes %q", trace.Notes)
	}
	if wrong := enginetest.WordErrors(t, pcm, sampleRate, "Not again. I have to do the whole thing from the start.", "en"); wrong > 0.25 {
		t.Errorf("%.0f %% of the words are wrong", 100*wrong)
	}
	for _, tag := range spec.Tags {
		if _, ok := e.model.tokenizer.tags[tag.Text]; !ok {
			t.Errorf("the model does not know %s", tag.Text)
		}
	}
	in.Spans[0].Text = "[laugh]"
	if pcm, _ := enginetest.Speak(t, e, in); len(pcm) == 0 || len(pcm) > 6*sampleRate {
		t.Errorf("a tag alone lasts %.1f s", float64(len(pcm))/sampleRate)
	}
}

// TestManyTags has a try that used to end after the sounds, before the words.
func TestManyTags(t *testing.T) {
	spec, choice, e := load8(t)
	in := enginetest.Input(spec, choice, "[laugh] [cough] [sigh] [groan] [shush] Well then, let us begin.")
	in.Voice, in.Seed = "bill_boerst", 3
	pcm, _ := enginetest.Speak(t, e, in)
	if wrong := enginetest.WordErrors(t, pcm, sampleRate, "Well then, let us begin.", "en"); wrong > 0.6 { // a sound can be taken for a word
		t.Errorf("%.0f %% of the words are wrong", 100*wrong)
	}
}

func TestNothingToSay(t *testing.T) {
	spec, choice, e := load8(t)
	for _, text := range []string{"", "...", "日本", "😀"} {
		if pcm, trace := enginetest.Speak(t, e, enginetest.Input(spec, choice, text)); len(pcm) > 0 || len(trace.Notes) == 0 {
			t.Errorf("%q: %d samples, notes %q", text, len(pcm), trace.Notes)
		}
	}
}

func TestWrongRequests(t *testing.T) {
	spec, choice, e := load8(t)
	for name, change := range map[string]func(*core.Input){
		"unknown voice":     func(in *core.Input) { in.Voice = "nobody" },
		"missing recording": func(in *core.Input) { in.Voice, in.Clone = "", &core.Clone{ID: "me", WAV: "gone.wav"} },
		"endless text":      func(in *core.Input) { in.Spans[0].Text = strings.Repeat("no ", 4000) },
		"encoder not here": func(in *core.Input) {
			dir := t.TempDir()
			in.Voice, in.Clone = "", &core.Clone{ID: "me", WAV: enginetest.Recording(t, dir, tone(6, 0.2), sampleRate), CacheDir: dir}
			e.cloner.Options.File = func(string) (string, error) { return "", errors.New("not downloaded") }
		},
	} {
		in := enginetest.Input(spec, choice, "Good morning.")
		change(&in)
		var forPeople *core.UserError
		if _, err := e.Speak(t.Context(), in, func([]float32) error { return nil }); !errors.As(err, &forPeople) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	// the engine goes on working
	if pcm, _ := enginetest.Speak(t, e, enginetest.Input(spec, choice, "Good morning.")); len(pcm) == 0 {
		t.Error("no sound after errors")
	}
}

func TestDamagedFiles(t *testing.T) {
	spec := enginetest.Spec(t, "chatterbox")
	good := enginetest.Options(t, spec, core.Choice{Variant: "int8", Language: "en"})
	damaged := t.TempDir() // a folder in place of a file
	for _, f := range spec.Needed(good.Choice) {
		if f.Path == "LICENSE" || strings.HasSuffix(f.Path, ".data") {
			continue // not opened by us
		}
		o := good
		o.File = func(p string) (string, error) {
			if p == f.Path {
				return damaged, nil
			}
			return good.File(p)
		}
		if e, err := open(t.Context(), o); err == nil {
			e.Close()
			t.Errorf("%s: no error", path.Base(f.Path))
		}
	}
}
