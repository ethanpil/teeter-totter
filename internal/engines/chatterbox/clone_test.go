package chatterbox

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
	"github.com/ethanpil/teeter-totter/internal/ort"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

// tone changes in loudness, like speech.
func tone(seconds, amplitude float64) []float32 {
	pcm := make([]float32, int(sampleRate*seconds))
	for i := range pcm {
		at := float64(i) / sampleRate
		pcm[i] = float32(amplitude * math.Sin(2*math.Pi*440*at) * (1 + 0.5*math.Sin(2*math.Pi*3*at)))
	}
	return pcm
}

func TestLoadRecording(t *testing.T) {
	for _, c := range []struct {
		name    string
		seconds float64
		r       recording
		want    float64 // seconds
	}{
		{"short enough", 7, recording{15, true}, 7},
		{"long", 20, recording{15, true}, 15},
		{"less wanted", 20, recording{6, false}, 6},
	} {
		pcm, err := load(enginetest.Recording(t, t.TempDir(), tone(c.seconds, 0.2), sampleRate), c.r)
		if err != nil || len(pcm) != int(c.want*sampleRate) {
			t.Fatalf("%s: %d samples, %v", c.name, len(pcm), err)
		}
		if loud := sound.Loudness(pcm, sampleRate); (math.Abs(loud-usualLoudness) < 0.3) != c.r.level {
			t.Errorf("%s: %.1f LUFS", c.name, loud)
		}
	}
}

func TestBadRecordings(t *testing.T) {
	quietStart := append(make([]float32, 16*sampleRate), tone(2, 0.2)...)
	damaged := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(damaged, []byte("RIFF"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string]string{
		"missing":          filepath.Join(t.TempDir(), "gone.wav"),
		"damaged":          damaged,
		"empty":            enginetest.Recording(t, t.TempDir(), nil, sampleRate),
		"silent":           enginetest.Recording(t, t.TempDir(), make([]float32, 8*sampleRate), sampleRate),
		"silent beginning": enginetest.Recording(t, t.TempDir(), quietStart, sampleRate),
		"exactly 5 s":      enginetest.Recording(t, t.TempDir(), tone(5, 0.2), sampleRate),
	} {
		var forPeople *core.UserError
		if _, err := load(file, recording{15, true}); !errors.As(err, &forPeople) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func testVoice() voice {
	v := voice{style: make([]float32, 2*width), speaker: make([]float32, speakerSize), speech: []int64{7, startOfSpeech - 1}, sound: make([]float32, 4*pitchBands)}
	v.style[1], v.speaker[2], v.sound[3] = 0.5, -3, -11.5
	return v
}

func TestVoiceParts(t *testing.T) {
	good := testVoice().bytes()
	for name, change := range map[string]func(*voice){
		"no style":         func(v *voice) { v.style = nil },
		"no speech":        func(v *voice) { v.speech, v.sound = nil, nil },
		"stop in speech":   func(v *voice) { v.speech[0] = endOfSpeech },
		"too little sound": func(v *voice) { v.sound = v.sound[pitchBands:] },
		"not a number":     func(v *voice) { v.speaker[0] = float32(math.NaN()) },
	} {
		v := testVoice()
		change(&v)
		if _, err := parseVoice(v.bytes()); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	for _, b := range [][]byte{nil, good[:3], good[:len(good)-2], append(good, 0)} {
		if _, err := parseVoice(b); err == nil {
			t.Errorf("%d bytes: no error", len(b))
		}
	}
	v := testVoice()
	v.sound = v.sound[pitchBands:]
	v.even()
	if err := v.check(); err != nil || len(v.speech) != 1 || v.sound[len(v.sound)-1] != 0 {
		t.Errorf("%d numbers of speech, %v", len(v.speech), err)
	}
}

func TestBuiltInVoices(t *testing.T) {
	spec := enginetest.Spec(t, "chatterbox")
	files, err := voices.ReadDir("voices")
	if err != nil || len(files) != len(spec.Voices) {
		t.Errorf("%d files for %d voices, %v", len(files), len(spec.Voices), err)
	}
	for _, v := range spec.Voices {
		if _, err := builtIn(v.ID); err != nil {
			t.Errorf("%s: %v", v.ID, err)
		}
	}
}

// TestClone has the model copy two of its own voices from their sound.
func TestClone(t *testing.T) {
	spec := enginetest.Spec(t, "chatterbox")
	for _, variant := range spec.Variants {
		t.Run(variant.ID, func(t *testing.T) {
			choice := core.Choice{Variant: variant.ID, Language: "en", Cloning: true}
			e := enginetest.Load(t, spec, choice)
			pitches := map[string]float64{}
			for _, id := range []string{"caro_davy", "peter_yearsley"} {
				in := enginetest.Input(spec, choice, longSentence)
				in.Voice, in.Seed = id, 1
				original, _ := enginetest.Speak(t, e, in)
				dir := t.TempDir()
				in.Voice, in.Clone = "", &core.Clone{ID: id, WAV: enginetest.Recording(t, dir, original, sampleRate), CacheDir: dir}
				in.Spans[0].Text = sentence
				copied, trace := enginetest.Speak(t, e, in)
				was, is := enginetest.Pitch(original, sampleRate), enginetest.Pitch(copied, sampleRate)
				t.Logf("%s: pitch %.0f Hz, copy %.0f Hz, %.1f s to prepare", id, was, is, trace.PrepareSecs)
				if math.Abs(is/was-1) > 0.25 {
					t.Errorf("%s: pitch %.0f Hz, copy %.0f Hz", id, was, is)
				}
				pitches[id] = is
				if wrong := enginetest.WordErrors(t, copied, sampleRate, sentence, "en"); wrong > 0.2 {
					t.Errorf("%s: %.0f %% of the words are wrong", id, 100*wrong)
				}
			}
			if pitches["caro_davy"] < 1.3*pitches["peter_yearsley"] {
				t.Errorf("the copies are not different enough: %v", pitches)
			}
		})
	}
}

func TestCloneCache(t *testing.T) {
	spec := enginetest.Spec(t, "chatterbox")
	choice := core.Choice{Variant: "int8", Language: "en", Cloning: true}
	o := enginetest.Options(t, spec, choice)
	encoders := 0
	find := o.File
	o.File = func(path string) (string, error) {
		if strings.Contains(path, "encoder") {
			encoders++
		}
		return find(path)
	}
	dir := t.TempDir()
	in := enginetest.Input(spec, choice, "Good morning.")
	in.Clone = &core.Clone{ID: "me", WAV: enginetest.Recording(t, dir, tone(7, 0.2), sampleRate), CacheDir: dir}
	var clips [][]float32
	speak := func(what string, want int) {
		t.Helper()
		e, err := open(t.Context(), o)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		pcm, trace := enginetest.Speak(t, e, in)
		if encoders != want || len(trace.Notes) > 0 && what != "folder gone" {
			t.Errorf("%s: the encoder ran %d times, want %d; notes %q", what, encoders, want, trace.Notes)
		}
		clips = append(clips, pcm)
	}
	speak("first time", 1)
	speak("from the cache", 1)
	if len(clips[0]) != len(clips[1]) {
		t.Errorf("%d samples from the cache, %d before", len(clips[1]), len(clips[0]))
	}
	in.Settings["clone_seconds"] = 6
	speak("another length", 2)
	in.Clone.CacheDir = filepath.Join(dir, "gone")
	speak("folder gone", 3)
}

// TestBuiltInVoicesAreCopies makes the voices with a known recording again.
func TestBuiltInVoicesAreCopies(t *testing.T) {
	spec := enginetest.Spec(t, "chatterbox")
	c := newCloner(enginetest.Options(t, spec, core.Choice{Variant: "full", Language: "en", Cloning: true}))
	if err := ort.Init(""); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"bill_boerst", "caro_davy", "peter_yearsley", "stuart_bell"} {
		file := filepath.Join(os.Getenv("TT_MODELS"), "kyutai/tts-voices/voice-zero", id+".wav")
		if _, err := os.Stat(file); err != nil {
			t.Skip(err)
		}
		made, _, err := c.voice(t.Context(), &core.Clone{WAV: file, CacheDir: t.TempDir()}, recording{15, true})
		if err != nil {
			t.Fatal(err)
		}
		kept, err := builtIn(id)
		if err != nil {
			t.Fatal(err)
		}
		same := 0
		for i := range min(len(made.speech), len(kept.speech)) {
			if made.speech[i] == kept.speech[i] {
				same++
			}
		}
		if len(made.speech) != len(kept.speech) || float64(same) < 0.95*float64(len(kept.speech)) {
			t.Errorf("%s: %d of %d numbers are the same", id, same, len(kept.speech))
		}
	}
}
