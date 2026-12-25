package piper

import (
	"errors"
	"io/fs"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
)

func choose(spec *core.ModelSpec, voice string) core.Choice {
	return core.Choice{Variant: "standard", Language: spec.Voice(voice).Languages[0], Voice: voice}
}

// TestSound compares the sound with what onnxruntime gives in Python for the
// same phonemes.
func TestSound(t *testing.T) {
	spec := enginetest.Spec(t, "piper")
	for _, g := range readJSON[[]struct {
		Voice, Text string
		Speaker     int
		Length      float64
		Samples     int
		RMS, Peak   float64
		At          []int
		Values      []float64
	}](t, "sound.json") {
		t.Run(g.Voice+"/"+g.Text, func(t *testing.T) {
			choice := choose(spec, g.Voice)
			in := steady(spec, choice, g.Text)
			in.Speaker = g.Speaker
			in.Settings["speed"] = 1 / g.Length
			in.Settings["normalize"] = 0
			pcm, _ := enginetest.Speak(t, enginetest.Load(t, spec, choice), in)
			if len(pcm) != g.Samples {
				t.Fatalf("%d samples, want %d", len(pcm), g.Samples)
			}
			if rms, peak := measure(pcm); math.Abs(rms/g.RMS-1) > 0.01 || math.Abs(peak/g.Peak-1) > 0.01 {
				t.Errorf("rms %v and peak %v, want %v and %v", rms, peak, g.RMS, g.Peak)
			}
			for i, at := range g.At {
				if got := float64(pcm[at]); math.Abs(got-g.Values[i]) > 0.01 {
					t.Errorf("sample %d is %v, want %v", at, got, g.Values[i])
				}
			}
		})
	}
}

func measure(pcm []float32) (rms, peak float64) {
	for _, x := range pcm {
		rms += float64(x) * float64(x)
		peak = max(peak, math.Abs(float64(x)))
	}
	return math.Sqrt(rms / float64(len(pcm))), peak
}

// steady returns input that sounds the same every time, so that a test which
// passes keeps passing.
func steady(spec *core.ModelSpec, choice core.Choice, text string) core.Input {
	in := enginetest.Input(spec, choice, text)
	in.Settings["noise_scale"], in.Settings["noise_w"] = 0, 0
	return in
}

func TestSpeech(t *testing.T) {
	tests := []struct {
		voice, text, asr string
		most             float64 // share of wrong words
	}{
		{"en_US-kristin-medium", "The morning train was late again, so she bought a coffee and read her book. Do you like quiet stations?", "en", 0.15},
		{"es_ES-davefx-medium", "Buenos días. El tren de la mañana llegó tarde, así que compró un café y leyó su libro.", "es", 0.2},
		{"de_DE-thorsten-medium", "Guten Morgen. Der Zug hatte wieder Verspätung, also kaufte sie einen Kaffee und las ihr Buch.", "de", 0.2},
		{"fr_FR-siwis-medium", "Bonjour. Le train du matin était en retard, alors elle a acheté un café et lu son livre.", "fr", 0.2},
		{"ru_RU-denis-medium", "Доброе утро. Поезд опять опоздал, поэтому она купила кофе и читала свою книгу.", "ru", 0.15},
		{"hi_IN-rohan-medium", "सुबह की ट्रेन देर से आई। उसने एक कप चाय खरीदी।", "hi", 0.3},
		{"uk_UA-ukrainian_tts-medium", "Доброго ранку. Потяг знову запізнився, тому вона купила каву і читала свою книгу.", "uk", 0.2},
	}
	spec := enginetest.Spec(t, "piper")
	for _, tt := range tests {
		t.Run(tt.voice, func(t *testing.T) {
			choice := choose(spec, tt.voice)
			e := enginetest.Load(t, spec, choice)
			pcm, trace := enginetest.Speak(t, e, steady(spec, choice, tt.text))
			t.Logf("%+v", trace)
			if wrong := enginetest.WordErrors(t, pcm, e.SampleRate(tt.voice), tt.text, tt.asr); wrong > tt.most {
				t.Errorf("%.0f%% of the words are wrong", wrong*100)
			}
		})
	}
}

// TestSpeechWithHelper covers the languages whose vowels are added first.
func TestSpeechWithHelper(t *testing.T) {
	spec := enginetest.Spec(t, "piper")
	tests := []struct {
		voice, text, asr string
		sent             string // part of what the voice must get
		most             float64
	}{
		{"ar_JO-kareem-medium", "صباح الخير، كيف حالك اليوم؟ ذهب الولد إلى المدرسة في الصباح.", "ar", "صَبَاحُ", 0.3},
		{"he_IL-saspeech-medium", "בוקר טוב. הרכבת איחרה שוב, אז היא קנתה קפה וקראה ספר.", "he", "קָפֶה", 0.4},
	}
	for _, tt := range tests {
		t.Run(tt.voice, func(t *testing.T) {
			choice := choose(spec, tt.voice)
			e := enginetest.Load(t, spec, choice)
			pcm, trace := enginetest.Speak(t, e, steady(spec, choice, tt.text))
			t.Logf("%+v", trace)
			if !strings.Contains(trace.Sent, tt.sent) || len(trace.Notes) > 0 {
				t.Errorf("not prepared: %+v", trace)
			}
			if wrong := enginetest.WordErrors(t, pcm, e.SampleRate(tt.voice), tt.text, tt.asr); wrong > tt.most {
				t.Errorf("%.0f%% of the words are wrong", wrong*100)
			}
		})
	}
}

func TestTypedIPA(t *testing.T) {
	spec := enginetest.Spec(t, "piper")
	choice := choose(spec, "en_US-kristin-medium")
	e := enginetest.Load(t, spec, choice)
	in := steady(spec, choice, "")
	in.Spans = []core.Span{{Text: "Her favourite animal is an "}, {IPA: "ˈɛlɪfənt", Word: "xyzzy"}, {Text: ". It is grey."}}
	pcm, _ := enginetest.Speak(t, e, in)
	if wrong := enginetest.WordErrors(t, pcm, e.SampleRate(choice.Voice), "Her favourite animal is an elephant. It is grey.", "en"); wrong > 0.25 {
		t.Errorf("%.0f%% of the words are wrong", wrong*100)
	}
}

// TestSettings uses the smallest voice, without variation, so lengths are exact.
func TestSettings(t *testing.T) {
	spec := enginetest.Spec(t, "piper")
	choice := choose(spec, "nl_BE-nathalie-x_low")
	e := enginetest.Load(t, spec, choice)
	rate := e.SampleRate(choice.Voice)
	speak := func(change map[string]float64) []float32 {
		in := steady(spec, choice, "Goedemorgen. Hoe gaat het met je?")
		in.Settings["sentence_silence"] = 0
		for id, v := range change {
			in.Settings[id] = v
		}
		pcm, _ := enginetest.Speak(t, e, in)
		return pcm
	}
	plain := speak(nil)
	if again := speak(nil); !slices.Equal(plain, again) {
		t.Error("differs from run to run without variation")
	}
	if _, peak := measure(plain); peak != 1 {
		t.Errorf("peak %v, want 1", peak)
	}
	if got, want := len(speak(map[string]float64{"sentence_silence": 0.5})), len(plain)+rate/2; got != want {
		t.Errorf("one pause: %d samples, want %d", got, want)
	}
	// Short sounds cannot get shorter, so this is less than twice as fast.
	if got := float64(len(speak(map[string]float64{"speed": 2}))) / float64(len(plain)); got > 0.8 {
		t.Errorf("twice as fast takes %.2f of the time", got)
	}
	if _, peak := measure(speak(map[string]float64{"volume": 0.5})); math.Abs(peak-0.5) > 1e-3 {
		t.Errorf("half volume: peak %v", peak)
	}
	if _, peak := measure(speak(map[string]float64{"normalize": 0})); peak > 0.95 {
		t.Errorf("not normalized: peak %v", peak)
	}
	// Far outside the range of the control, as a hand-made model file could ask.
	if got := len(speak(map[string]float64{"noise_w": 50})); got > 3*len(plain) {
		t.Errorf("rhythm ran away: %d samples instead of %d", got, len(plain))
	}
}

func TestStops(t *testing.T) {
	spec := enginetest.Spec(t, "piper")
	choice := choose(spec, "en_US-kristin-medium")
	// One long sentence, so that it has to stop inside a run of the model.
	text := strings.Repeat("the train was late again and she bought a coffee ", 8)
	enginetest.Stops(t, enginetest.Load(t, spec, choice), enginetest.Input(spec, choice, text))
}

func TestChangeVoice(t *testing.T) {
	spec := enginetest.Spec(t, "piper")
	first, second := choose(spec, "nl_BE-nathalie-x_low"), choose(spec, "en_GB-vctk-medium")
	enginetest.Options(t, spec, second)
	e := enginetest.Load(t, spec, first)
	if a, b := e.SampleRate(first.Voice), e.SampleRate(second.Voice); a != 16000 || b != 22050 {
		t.Errorf("sample rates %d and %d", a, b)
	}
	in := enginetest.Input(spec, second, "Hello there.")
	enginetest.Speak(t, e, in)

	nothing := func([]float32) error { t.Error("made a sound"); return nil }
	for _, speaker := range []int{-1, 109} {
		in.Speaker = speaker
		if _, err := e.Speak(t.Context(), in, nothing); !isForPeople(err) {
			t.Errorf("speaker %d: got %v", speaker, err)
		}
	}
	in.Voice = "gone"
	if _, err := e.Speak(t.Context(), in, nothing); !isForPeople(err) {
		t.Errorf("unknown voice: got %v", err)
	}
	enginetest.Speak(t, e, enginetest.Input(spec, first, "Goedemorgen.")) // still works
}

func isForPeople(err error) bool {
	var u *core.UserError
	return errors.As(err, &u)
}

func TestFindFiles(t *testing.T) {
	file := func(path string, voices ...string) core.File { return core.File{Path: path, Voices: voices} }
	spec := &core.ModelSpec{Files: []core.File{
		file("a/a.onnx", "a"), file("a/a.onnx.json", "a"), file("a/a.MODEL_CARD.md", "a"),
		file("b/b.onnx", "b"), file("b/b.onnx.json", "b"), file("vowels.onnx", "b"),
		file("c.onnx", "c"), file("c.onnx.json", "c"), file("d.onnx", "c"), file("d.onnx.json", "c"),
		file("gone.onnx", "gone"), file("gone.onnx.json", "gone"),
	}}
	o := core.LoadOptions{Spec: spec, File: func(path string) (string, error) {
		if strings.HasPrefix(path, "gone") {
			return "", fs.ErrNotExist
		}
		return filepath.Join("models", path), nil
	}}
	in := func(path string) string { return filepath.Join("models", path) }
	for _, tt := range []struct {
		voice string
		want  voiceFiles
		fails bool
	}{
		{"a", voiceFiles{model: in("a/a.onnx"), config: in("a/a.onnx.json")}, false},
		{"b", voiceFiles{model: in("b/b.onnx"), config: in("b/b.onnx.json"), helper: in("vowels.onnx")}, false},
		{"c", voiceFiles{}, true},
		{"gone", voiceFiles{}, true},
		{"unknown", voiceFiles{}, true},
	} {
		got, err := findFiles(o, tt.voice)
		if got != tt.want || (err != nil) != tt.fails {
			t.Errorf("%s: got %+v, %v", tt.voice, got, err)
		}
	}
}
