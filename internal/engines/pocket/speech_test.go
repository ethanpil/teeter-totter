package pocket

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
	"github.com/ethanpil/teeter-totter/internal/text/numbers"
)

// choiceOf returns the version and language of a folder of the repository.
func choiceOf(spec *core.ModelSpec, folder string) core.Choice {
	for _, f := range spec.Files {
		if f.Path == folder+"/bundle.json" {
			return core.Choice{Variant: f.Variants[0], Language: f.Languages[0]}
		}
	}
	return core.Choice{}
}

func rms(pcm []float32) float64 {
	sum := 0.0
	for _, x := range pcm {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum / float64(max(1, len(pcm))))
}

// TestSound compares with the reference in Python at temperature 0, where
// nothing is random. Compressed models differ a little between processors.
func TestSound(t *testing.T) {
	g := readJSON[struct {
		Cases []struct {
			Bundle, Voice, Text, Prepared string
			IDs                           []int64
			Frames                        int
			RMS                           float64 `json:"audio_rms"`
		}
	}](t, "testdata/engine.json")
	spec := enginetest.Spec(t, "pocket")
	for _, c := range g.Cases {
		t.Run(c.Bundle, func(t *testing.T) {
			choice := choiceOf(spec, c.Bundle)
			choice.Voice = c.Voice
			e := enginetest.Load(t, spec, choice)
			in := enginetest.Input(spec, choice, c.Text)
			in.Settings["temperature"] = 0
			pcm, trace := enginetest.Speak(t, e, in)
			if frames := len(pcm) / 1920; frames < c.Frames-2 || frames > c.Frames+2 {
				t.Errorf("%d frames, want %d", frames, c.Frames)
			}
			if trace.Sent != c.Prepared || trace.Tokens != len(c.IDs) {
				t.Errorf("sent %q with %d tokens, want %q with %d", trace.Sent, trace.Tokens, c.Prepared, len(c.IDs))
			}
			if got := rms(pcm); math.Abs(got/c.RMS-1) > 0.15 {
				t.Errorf("rms %v, want about %v", got, c.RMS)
			}
		})
	}
}

// sentences have the numbers as the speech recognition writes them.
var sentences = map[string][]string{
	"en": {sentence, "That was a damn good fucking joke, you lucky bastard. Holy shit, I laughed my ass off."},
	"fr": {"Le vieux gardien du phare descendit lentement vers le port et attendit le train du soir.", "Le 3 mai 2024, 21 passagers attendent depuis 1998."},
	"de": {"Der alte Leuchtturmwärter ging langsam zum Hafen hinunter und wartete auf den Abendzug.", "Am 3. Mai 1998 kamen 25 Leute."},
	"es": {"El viejo farero bajó despacio hasta el puerto y esperó el tren de la tarde.", "El 3 de mayo vinieron 21 personas."},
	"it": {"Il vecchio guardiano del faro scese lentamente verso il porto e aspettò il treno della sera.", "Il 3 maggio 1998 sono venute 25 persone."},
	"pt": {"O velho faroleiro desceu devagar até o porto e esperou o trem da noite.", "No dia 3 de maio vieram 200 pessoas."},
	"nl": {"De oude vuurtorenwachter liep langzaam naar de haven en wachtte op de avondtrein.", "Op 3 mei 1998 kwamen er 25 mensen."},
}

func TestSpeech(t *testing.T) {
	spec := enginetest.Spec(t, "pocket")
	for _, v := range spec.Variants {
		for _, l := range spec.Languages {
			if !v.Speaks(l.Code) {
				continue
			}
			t.Run(v.ID+"/"+l.Code, func(t *testing.T) {
				choice := core.Choice{Variant: v.ID, Language: l.Code, Voice: l.Voice}
				if choice.Voice == "" {
					choice.Voice = "alba"
				}
				e := enginetest.Load(t, spec, choice)
				var pcm []float32
				for _, s := range sentences[l.Code] {
					p, trace := enginetest.Speak(t, e, enginetest.Input(spec, choice, numbers.Spell(s, l.Code)))
					if len(trace.Notes) > 0 {
						t.Error(trace.Notes)
					}
					pcm = append(append(pcm, p...), make([]float32, spec.SampleRate/2)...)
				}
				if wrong := enginetest.WordErrors(t, pcm, spec.SampleRate, strings.Join(sentences[l.Code], " "), l.Code); wrong > 0.2 {
					t.Errorf("%.0f%% of the words are wrong", wrong*100)
				}
			})
		}
	}
}

func TestStops(t *testing.T) {
	spec := enginetest.Spec(t, "pocket")
	choice := core.Choice{Variant: "standard", Language: "en", Voice: "alba"}
	enginetest.Stops(t, enginetest.Load(t, spec, choice), enginetest.Input(spec, choice, strings.Repeat(sentence+" ", 5)))
}

func TestSettings(t *testing.T) {
	spec := enginetest.Spec(t, "pocket")
	choice := core.Choice{Variant: "standard", Language: "en", Voice: "alba"}
	e := enginetest.Load(t, spec, choice)
	speak := func(change func(*core.Input)) ([]float32, core.Trace) {
		in := enginetest.Input(spec, choice, sentence)
		in.Seed = 7
		change(&in)
		return enginetest.Speak(t, e, in)
	}
	set := func(id string, v float64) func(*core.Input) { return func(in *core.Input) { in.Settings[id] = v } }
	usual, trace := speak(func(*core.Input) {})
	if len(trace.Notes) > 0 {
		t.Error(trace.Notes)
	}
	if again, _ := speak(func(*core.Input) {}); !slices.Equal(usual, again) {
		t.Error("the same seed gave another sound")
	}
	if other, _ := speak(func(in *core.Input) { in.Seed = 8 }); slices.Equal(usual, other) {
		t.Error("another seed gave the same sound")
	}
	for id, v := range map[string]float64{"steps": 2, "noise_limit": 0.5, "temperature": 0.5} {
		if other, _ := speak(set(id, v)); slices.Equal(usual, other) {
			t.Errorf("%s makes no difference", id)
		}
	}
	short, _ := speak(set("tail", 0))
	long, _ := speak(set("tail", 10))
	if len(long)-len(short) != 10*1920 {
		t.Errorf("%d and %d samples, want 10 frames of difference", len(short), len(long))
	}
	parts, _ := speak(set("part_length", 10))
	if len(parts) < len(usual) {
		t.Errorf("%d samples in parts, %d in one", len(parts), len(usual))
	}
	hard, _ := speak(set("fade_in", 0))
	if hard[60] == usual[60] || hard[500] != usual[500] {
		t.Error("the soft start does not work")
	}
	mixed, _ := speak(func(in *core.Input) {
		in.Blend = []core.VoiceMix{{Voice: "alba", Weight: 1}, {Voice: "paul", Weight: 1}}
	})
	if slices.Equal(mixed, usual) {
		t.Error("a mix sounds like one voice")
	}
	alone, _ := speak(func(in *core.Input) {
		in.Blend = []core.VoiceMix{{Voice: "alba", Weight: 2}, {Voice: "paul", Weight: 0}}
	})
	if !slices.Equal(alone, usual) {
		t.Error("a mix of one voice differs from it")
	}
	// Too little time stands for a model that never ends.
	stopped, trace := speak(set("length_limit", 0.2))
	if len(trace.Notes) != 1 || !strings.Contains(trace.Notes[0], "did not find the end") || len(stopped) >= len(usual) {
		t.Errorf("%d samples, %q", len(stopped), trace.Notes)
	}
	nothing, trace := speak(func(in *core.Input) { in.Spans = []core.Span{{Text: "?! …"}} })
	if len(nothing) > 0 || len(trace.Notes) != 1 {
		t.Errorf("%d samples, %q", len(nothing), trace.Notes)
	}
}

func TestWrongRequests(t *testing.T) {
	spec := enginetest.Spec(t, "pocket")
	choice := core.Choice{Variant: "tiny", Language: "en", Voice: "alba"}
	e := enginetest.Load(t, spec, choice)
	nothing := func([]float32) error { t.Error("made a sound"); return nil }
	for name, c := range map[string]struct {
		change    func(*core.Input)
		forPeople bool
	}{
		"unknown voice":    {func(in *core.Input) { in.Voice = "gone" }, true},
		"no share":         {func(in *core.Input) { in.Blend = []core.VoiceMix{{Voice: "alba"}} }, true},
		"no recording":     {func(in *core.Input) { in.Clone = &core.Clone{ID: "x", WAV: "gone.wav", CacheDir: t.TempDir()} }, true},
		"other language":   {func(in *core.Input) { in.Language = "fr" }, false},
		"unknown in a mix": {func(in *core.Input) { in.Blend = []core.VoiceMix{{Voice: "gone", Weight: 1}} }, true},
	} {
		in := enginetest.Input(spec, choice, "Hello.")
		c.change(&in)
		var forPeople *core.UserError
		if _, err := e.Speak(t.Context(), in, nothing); err == nil || errors.As(err, &forPeople) != c.forPeople {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// TestVoiceFiles reads every voice of every bundle.
func TestVoiceFiles(t *testing.T) {
	spec := enginetest.Spec(t, "pocket")
	for _, v := range spec.Variants {
		for _, l := range spec.Languages {
			if !v.Speaks(l.Code) {
				continue
			}
			o := enginetest.Options(t, spec, core.Choice{Variant: v.ID, Language: l.Code})
			m := &model{}
			if err := m.read(o); err != nil {
				t.Fatal(err)
			}
			e := &engine{options: o, model: m}
			for _, voice := range spec.Voices {
				if got, err := e.preset(voice.ID); err != nil || got.frames() < 50 {
					t.Errorf("%s/%s/%s: %d frames, %v", v.ID, l.Code, voice.ID, got.frames(), err)
				}
			}
		}
	}
}

// TestDamagedFiles checks that a bad file is reported and nothing is left open.
func TestDamagedFiles(t *testing.T) {
	spec := enginetest.Spec(t, "pocket")
	o := enginetest.Options(t, spec, core.Choice{Variant: "tiny", Language: "en"})
	find := o.File
	for _, name := range []string{"bundle.json", "tokenizer.model", "bos_before_voice.npy", "flow_lm_main_int8.onnx", "mimi_decoder.onnx"} {
		o.File = func(path string) (string, error) {
			if strings.HasSuffix(path, "/"+name) {
				return write(t, name, []byte("damaged")), nil
			}
			return find(path)
		}
		if e, err := open(t.Context(), o); err == nil {
			t.Errorf("%s: no error", name)
			_ = e.Close()
		}
	}
}

func TestNoise(t *testing.T) {
	for _, c := range []struct{ temperature, limit, spread float64 }{
		{0, 0, 0}, {0.25, 0, 0.5}, {1, 0, 1}, {1, 3, 0.985}, {1, 0.001, 0},
	} {
		frame := make([]float32, 100_000)
		newNoise(1, c.temperature, c.limit).fill(frame)
		if got := rms(frame); math.Abs(got-c.spread) > 0.01 {
			t.Errorf("%+v: spread %v", c, got)
		}
		for _, v := range frame {
			if c.limit > 0 && math.Abs(float64(v)) > c.limit {
				t.Fatalf("%+v: got %v", c, v)
			}
		}
	}
}
