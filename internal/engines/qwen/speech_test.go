package qwen

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
	"github.com/ethanpil/teeter-totter/internal/sound"
	planner "github.com/ethanpil/teeter-totter/internal/text"
)

const (
	rude   = "That was a damn good fucking joke, you lucky bastard. Holy shit, I laughed my ass off."
	calmly = "A calm, low voice of a middle-aged man with a British accent."
)

var (
	ready    = core.Choice{Variant: "customvoice", Language: "en", Voice: "ryan"}
	designed = core.Choice{Variant: "voicedesign", Language: "en"}
)

func loadReal(t *testing.T, c core.Choice) *engine {
	t.Helper()
	return enginetest.Load(t, enginetest.Spec(t, "qwen"), c).(*engine)
}

func input(t *testing.T, c core.Choice, words, instruction string) core.Input {
	t.Helper()
	in := enginetest.Input(enginetest.Spec(t, "qwen"), c, words)
	in.Instruction, in.Seed = instruction, 1
	return in
}

// TestReference compares with programs in Python. The numbers of compressed
// networks differ a little between processors, so only the first frame has to be
// the same.
func TestReference(t *testing.T) {
	e := loadReal(t, ready)
	checkTokens(t, e.tokenizer)
	for _, c := range readJSON[[]promptCase](t, "testdata/prompts.json") {
		rows, err := e.tables.rows(t.Context(), c.prompt(t, e.tokenizer).positions())
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != len(c.RowLength)*width {
			t.Fatalf("%q: %d numbers, want %d rows", c.Text, len(rows), len(c.RowLength))
		}
		for i, want := range c.RowLength {
			sum := 0.0
			for _, x := range rows[i*width:][:width] {
				sum += float64(x) * float64(x)
			}
			if math.Abs(math.Sqrt(sum)-want) > 1e-3 {
				t.Errorf("%q: row %d has the length %.4f, want %.4f", c.Text, i, math.Sqrt(sum), want)
			}
		}
		for i := range c.First {
			first, last := rows[i], rows[len(rows)-width+i]
			if math.Abs(float64(first-c.First[i])) > 1e-4 || math.Abs(float64(last-c.Last[i])) > 1e-4 {
				t.Errorf("%q: number %d is %v and %v, want %v and %v", c.Text, i, first, last, c.First[i], c.Last[i])
			}
		}
	}

	likeliest := sampling{temperature: 1, topK: 1, topP: 1}
	hello := promptCase{Text: "Hello world.", Speaker: "ryan", Language: "en"}
	rows, err := e.tables.rows(t.Context(), hello.prompt(t, e.tokenizer).positions())
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := e.writer.write(t.Context(), rows, 20, 1, style{likeliest, likeliest, 1.05}, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := frame{1995, 1159, 355, 22, 1174, 1093, 625, 1814, 1058, 905, 1846, 1247, 1677, 889, 812, 901}
	if len(got) != 1 || got[0] != want {
		t.Errorf("the first frame is %v, want %v", got, want)
	}
}

type spoken struct {
	name, language, voice, instruction, words string
}

func checkSpeech(t *testing.T, variant string, cases []spoken) {
	t.Helper()
	e := loadReal(t, core.Choice{Variant: variant, Language: "en", Voice: "ryan"})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := input(t, core.Choice{Variant: variant, Language: c.language, Voice: c.voice}, c.words, c.instruction)
			pcm, trace := enginetest.Speak(t, e, in)
			if len(trace.Notes) > 0 || trace.Incomplete || trace.Sent != c.words {
				t.Errorf("sent %q, notes %q", trace.Sent, trace.Notes)
			}
			language := c.language
			if language == "und" {
				language = "de"
			}
			wrong := enginetest.WordErrors(t, pcm, sampleRate, c.words, language)
			if cjk := language == "zh" || language == "ja"; !cjk && wrong > 0.2 { // these have no blanks between words
				t.Errorf("%.0f %% of the words are wrong", 100*wrong)
			}
		})
	}
}

func TestReadyVoices(t *testing.T) {
	checkSpeech(t, "customvoice", []spoken{
		{"rude", "en", "ryan", "", rude},
		{"German", "de", "serena", "", "Der alte Mann ging langsam zum Hafen und wartete auf den Zug."},
		{"found out", "und", "aiden", "", "Der alte Mann ging langsam zum Hafen und wartete auf den Zug."},
		{"Spanish", "es", "sohee", "", "El viejo caminó despacio hasta el puerto y esperó el tren."},
		{"dialect", "zh", "eric", "", "今天天气很好，我们去公园吧。"},
	})
}

func TestDesignedVoices(t *testing.T) {
	checkSpeech(t, "voicedesign", []spoken{
		{"rude", "en", "", calmly, rude},
		{"French", "fr", "", "Une jeune femme, voix claire et joyeuse.", "Le vieux marin marchait lentement vers le port."},
	})
}

func TestDescriptionMakesTheVoice(t *testing.T) {
	e := loadReal(t, designed)
	pitch := func(description string) float64 {
		pcm, _ := enginetest.Speak(t, e, input(t, designed, "Good morning, everyone. Please take a seat.", description))
		return enginetest.Pitch(pcm, sampleRate)
	}
	man, girl := pitch("A gravelly, very deep voice of an old sea captain."), pitch("A bright, high-pitched voice of a young girl.")
	t.Logf("pitch %.0f Hz and %.0f Hz", man, girl)
	if girl < 1.4*man {
		t.Error("the voices are not different enough")
	}
}

func TestInstructionsChangeThePace(t *testing.T) {
	e := loadReal(t, ready)
	seconds := func(instruction string) float64 {
		samples := 0
		for seed := range int64(2) { // one clip alone says little
			in := input(t, ready, "I cannot believe that you did this to me again. We need to talk.", instruction)
			in.Seed = seed + 1
			pcm, _ := enginetest.Speak(t, e, in)
			samples += len(pcm)
		}
		return float64(samples) / sampleRate
	}
	slow, fast := seconds("Speak extremely slowly and sadly, with long pauses."), seconds("Speak very fast, excited and cheerful.")
	t.Logf("%.1f s slowly, %.1f s fast", slow, fast)
	if slow < 1.25*fast {
		t.Error("the instructions do not change the pace")
	}
}

// TestLongText speaks parts as the app makes them.
func TestLongText(t *testing.T) {
	const story = "The lighthouse keeper climbed the stairs every evening. He carried a small lamp and a book of old maps.\n\n" +
		"From the top he could see the fishing boats returning to the quiet harbor. Some nights the fog hid even the nearest rocks."
	spec := enginetest.Spec(t, "qwen")
	spec.Chunk.Max, spec.Chunk.Target = 110, 110 // so that a short text has a few parts
	e := loadReal(t, ready)
	parts := planner.Plan(story, planner.Options{Spec: spec, Language: "en", Tidy: true})
	if len(parts) < 3 {
		t.Fatalf("%d parts", len(parts))
	}
	var all []float32
	for _, p := range parts {
		pcm, trace := enginetest.Speak(t, e, input(t, ready, p.Text(), ""))
		if len(trace.Notes) > 0 {
			t.Errorf("%q: %q", p.Text(), trace.Notes)
		}
		all = append(append(all, pcm...), make([]float32, sampleRate/4)...)
	}
	if wrong := enginetest.WordErrors(t, all, sampleRate, story, "en"); wrong > 0.1 {
		t.Errorf("%.0f %% of the words are wrong", 100*wrong)
	}
}

func TestStops(t *testing.T) {
	enginetest.Stops(t, loadReal(t, ready), input(t, ready, "Good morning, everyone.", ""))
}

// soon runs work, cancels it after a while, and checks that it ends within a second.
func soon(t *testing.T, after time.Duration, work func(context.Context) error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var cancelled time.Time
	time.AfterFunc(after, func() {
		cancelled = time.Now()
		cancel()
	})
	err := work(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	late := time.Since(cancelled)
	t.Logf("stopped %v after the cancel", late)
	if late > time.Second {
		t.Error("that is too late")
	}
}

func TestLoadingStops(t *testing.T) {
	o := enginetest.Options(t, enginetest.Spec(t, "qwen"), ready)
	soon(t, 300*time.Millisecond, func(ctx context.Context) error {
		_, err := open(ctx, o)
		return err
	})
}

func TestDecodingStops(t *testing.T) {
	e := loadReal(t, ready)
	speech := make([]frame, 600)
	// Loading the decoder takes a second or two, so the first ends that, and the
	// second a block.
	for _, after := range []time.Duration{300 * time.Millisecond, 6 * time.Second} {
		soon(t, after, func(ctx context.Context) error {
			return e.decode(ctx, speech, decoding{150, 25}, func([]float32) error { return nil }, &core.Trace{})
		})
	}
	// The engine goes on after that.
	if pcm, _ := enginetest.Speak(t, e, input(t, ready, "Hello there.", "")); sound.RMS(pcm) < 0.01 {
		t.Error("nothing to hear")
	}
}

func TestLimitIsTold(t *testing.T) {
	e := loadReal(t, ready)
	in := input(t, ready, strings.Repeat("Good morning, everyone. ", 3), "Speak extremely slowly and sadly, with long pauses.")
	in.Settings["length_limit"] = 0.1 // less than the app allows
	pcm, trace := enginetest.Speak(t, e, in)
	if !trace.Incomplete || len(trace.Notes) != 1 || len(pcm) == 0 {
		t.Errorf("%d samples, %+v", len(pcm), trace)
	}
}

func TestNothingToSay(t *testing.T) {
	e := &engine{tokenizer: testTokenizer(t)}
	pcm, trace := enginetest.Speak(t, e, core.Input{Spans: []core.Span{{Text: "?! …"}}})
	if len(pcm) > 0 || len(trace.Notes) != 1 {
		t.Errorf("%d samples, notes %q", len(pcm), trace.Notes)
	}
}

func TestSuspiciousLength(t *testing.T) {
	words := strings.Repeat("a", 100)
	for _, c := range []struct {
		frames     int
		ended      bool
		incomplete bool
	}{{170, true, false}, {260, true, true}, {290, false, true}} {
		var trace core.Trace
		judge(&trace, text{words: words, size: measure(words)}, c.frames, c.ended)
		if trace.Incomplete != c.incomplete || (len(trace.Notes) == 1) != c.incomplete {
			t.Errorf("%d frames: %+v", c.frames, trace)
		}
	}
}

func TestMissingAndDamagedFiles(t *testing.T) {
	o := enginetest.Options(t, enginetest.Spec(t, "qwen"), ready)
	find := o.File
	damaged := filepath.Join(t.TempDir(), "kaputt ü.bin")
	if err := os.WriteFile(damaged, []byte("not a model"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, f := range o.Spec.Needed(ready) {
		if f.Path == "decoder_12hz_fp32.onnx" || strings.HasSuffix(f.Path, ".data") || strings.Contains(f.Path, "cp_heads/head_") && !strings.HasSuffix(f.Path, "head_14_q8.onnx") {
			continue // looked for later, or by the other file, or like the last one
		}
		gone := errors.New("gone")
		o.File = func(path string) (string, error) {
			if path == f.Path {
				return "", gone
			}
			return find(path)
		}
		if _, err := open(t.Context(), o); !errors.Is(err, gone) {
			t.Errorf("without %s: %v", f.Path, err)
		}
		o.File = func(path string) (string, error) {
			if path == f.Path {
				return damaged, nil
			}
			return find(path)
		}
		if _, err := open(t.Context(), o); err == nil {
			t.Errorf("damaged %s: no error", f.Path)
		}
	}
}

func TestSameSeedSameSpeech(t *testing.T) {
	e := loadReal(t, ready)
	first, _ := enginetest.Speak(t, e, input(t, ready, "Hello there.", ""))
	again, _ := enginetest.Speak(t, e, input(t, ready, "Hello there.", ""))
	if !slices.Equal(first, again) {
		t.Error("the same seed gave another clip")
	}
}
