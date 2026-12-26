package supertonic

import (
	"cmp"
	"encoding/json"
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
)

func readJSON[T any](t *testing.T, file string) (v T) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// numbers is the indexer of the model, which counts the characters it knows.
func numbers() indexer {
	x := make(indexer, 1<<16)
	next := int64(0)
	for r := range x {
		x[r] = -1
		if hasNumber(rune(r)) {
			x[r] = next
			next++
		}
	}
	return x
}

// TestText compares with the makers' Python code.
func TestText(t *testing.T) {
	x := numbers()
	for _, c := range readJSON[[]struct {
		Language, Text, Sent, Unknown string
		IDs                           []int64
	}](t, "testdata/text.json") {
		all := marked(prepare(c.Text, c.Language), c.Language)
		known, unknown := x.split(all)
		if all != c.Sent || string(unknown) != c.Unknown {
			t.Errorf("%q:\n got %q without %q\nwant %q without %q", c.Text, all, string(unknown), c.Sent, c.Unknown)
		}
		if ids := x.ids(known); !slices.Equal(ids, c.IDs) {
			t.Errorf("%q: got the numbers %v, want %v", c.Text, ids, c.IDs)
		}
	}
}

func TestEnglishWordsStayOutOfOtherLanguages(t *testing.T) {
	const text = "Obst, e.g., Birnen"
	for language, want := range map[string]string{"de": "Obst, e.g., Birnen.", "en": "Obst, for example, Birnen.", unsure: "Obst, for example, Birnen."} {
		if got := prepare(text, language); got != want {
			t.Errorf("%s: got %q, want %q", language, got, want)
		}
	}
}

// TestQuotations covers the marks that begin a quotation in German, Polish and
// Czech, which the makers' code leaves out. It also drops the space before a
// single mark, whichever one was typed.
func TestQuotations(t *testing.T) {
	for text, want := range map[string]string{
		"„Guten Morgen“, sagte er, „wie geht es dir?“": `"Guten Morgen", sagte er, "wie geht es dir?"`,
		"„Dzień dobry” i ‚cześć’":                      letters(`"Dzień dobry" i'cześć'`),
		"‟One‟ and ‛two‛.":                             `"One" and'two'.`,
		"E\u2011Mail\u2010Adresse.":                    "E-Mail-Adresse.",
	} {
		if got := prepare(text, "de"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		if left := unsupported(nil, core.Choice{Language: "de"}, text); len(left) > 0 {
			t.Errorf("%q: %q should be readable", text, string(left))
		}
	}
}

// TestLineBreaks still separate words when the text is not prepared.
func TestLineBreaks(t *testing.T) {
	e := engine{indexer: numbers()}
	for _, prepared := range []float64{0, 1} {
		texts, trace := e.read(core.Input{
			Spans: []core.Span{{Text: "first line\nsecond\tline\r\n\u2028third line ♥"}}, Settings: map[string]float64{"prepare": prepared},
		}, "en")
		got := strings.Join(strings.Fields(strings.Join(texts, "|")), " ")
		if !strings.HasPrefix(got, "<en>first line second line third line") {
			t.Errorf("prepare %v: got %q", prepared, got)
		}
		if prepared == 0 && !slices.Equal(trace.Notes, []string{"Left out, because this model does not know these characters: ♥"}) {
			t.Errorf("notes: %q", trace.Notes)
		}
	}
}

func TestNoise(t *testing.T) {
	for _, c := range readJSON[[]struct {
		Seed  uint64
		N     int
		First []float32
		SumSq float64
	}](t, "testdata/noise.json") {
		got := noise(c.Seed, c.N)
		sum := 0.0
		for _, x := range got {
			sum += float64(x) * float64(x)
		}
		if len(got) != c.N || math.Abs(sum-c.SumSq) > 1e-3 {
			t.Errorf("seed %d: %d numbers with a sum of squares of %v, want %d and %v", c.Seed, len(got), sum, c.N, c.SumSq)
		}
		for i, want := range c.First {
			if math.Abs(float64(got[i]-want)) > 1e-6 {
				t.Errorf("seed %d: number %d is %v, want %v", c.Seed, i, got[i], want)
			}
		}
	}
}

func TestParts(t *testing.T) {
	word := func(s string) core.Span { return core.Span{Text: s} }
	ha, breath, sighs := core.Span{Tag: "<laugh>"}, core.Span{Tag: "<breath>"}, core.Span{Tag: "<sigh>"}
	for _, tt := range []struct {
		name     string
		language string
		spans    []core.Span
		want     string // the parts as the model gets them, with L for a laugh and B for a breath
	}{
		{"no tag", "en", []core.Span{word("One. "), {IPA: "tuː", Word: "Two"}, word(".")}, "One. Two."},
		{"laugh at the end", "en", []core.Span{word("One. "), ha}, "One.|L."},
		{"laugh in the middle", "en", []core.Span{word("One "), ha, word(" two.")}, "One.|L.|two."},
		{"laugh at the start", "en", []core.Span{ha, word(" one.")}, "L.|one."},
		{"only a laugh", "en", []core.Span{ha}, "L."},
		{"breath at the end", "en", []core.Span{word("One. "), breath}, "One. B."},
		{"breath in the middle", "en", []core.Span{word("One "), breath, word(" two.")}, "One B.|two."},
		{"breath at the start", "en", []core.Span{breath, word(" one.")}, "B one."},
		{"sigh", "en", []core.Span{word("One. "), sighs}, "One. <sigh>."},
		{"sigh in Korean", "ko", []core.Span{word("One. "), sighs}, "One. <sigh> <sigh> <sigh>."},
		{"marks after it", "en", []core.Span{word("One "), ha, word("?! Two.")}, "One?!|L.|Two."},
		{"only marks after it", "en", []core.Span{word("One "), breath, word(".")}, "One. B."},
		{"a quotation", "en", []core.Span{word("\"One "), ha, word("\" two.")}, `"One.|L.|" two.`},
		{"two in a row", "en", []core.Span{word("One "), breath, word(" "), ha, word(" two "), breath}, "One.|B L.|two B."},
		{"nothing", "en", nil, ""},
	} {
		var got []string
		for _, p := range parts(tt.spans, tt.language) {
			if speakable(p) {
				got = append(got, prepare(p, tt.language))
			}
		}
		short := strings.NewReplacer("<laugh> <laugh> <laugh>", "L", "<breath> <breath> <breath>", "B").Replace(strings.Join(got, "|"))
		if short != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, short, tt.want)
		}
	}
}

func TestUnsupported(t *testing.T) {
	const text = "Añ 한 日本 д س न ½ @ [x] # _ – ☺ ♥ © ↔ Ⴀ Ⴀ ก א \n\t"
	if got := string(unsupported(nil, core.Choice{Language: "en"}, text)); got != "☺♥©↔Ⴀกא" {
		t.Errorf("got %q", got)
	}
}

func TestParseVoice(t *testing.T) {
	cube := func(rows, columns int, first float32) map[string][][][]float32 {
		out := make([][]float32, rows)
		for i := range out {
			out[i] = make([]float32, columns)
		}
		out[0][0] = first
		return map[string][][][]float32{"data": [][][]float32{out}}
	}
	file := func(sound, pace any) []byte {
		b, err := json.Marshal(map[string]any{"style_ttl": sound, "style_dp": pace, "metadata": map[string]string{}})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	sound, pace := cube(50, 256, 3), cube(8, 16, 4)
	v, err := parseVoice(file(sound, pace))
	if err != nil {
		t.Fatal(err)
	}
	if len(soundOf(v)) != soundSize || len(paceOf(v)) != paceSize || soundOf(v)[0] != 3 || paceOf(v)[0] != 4 {
		t.Errorf("got %d and %d numbers, starting with %v and %v", len(soundOf(v)), len(paceOf(v)), soundOf(v)[0], paceOf(v)[0])
	}
	for name, bad := range map[string][]byte{
		"not JSON":        []byte("{"),
		"nothing":         []byte("{}"),
		"too few rows":    file(cube(49, 256, 0), pace),
		"too few columns": file(sound, cube(8, 15, 0)),
		"text":            []byte(`{"style_ttl":{"data":"x"}}`),
		"too large":       []byte(strings.Replace(string(file(sound, pace)), "[3,", "[1e99,", 1)),
	} {
		if _, err := parseVoice(bad); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestLengthOf(t *testing.T) {
	if n, err := lengthOf([]float32{2}, 0.5); n != 4*sampleRate || err != nil {
		t.Errorf("got %d, %v", n, err)
	}
	for name, bad := range map[string][]float32{"none": nil, "two": {1, 1}, "zero": {0}, "too long": {1000}, "NaN": {float32(math.NaN())}} {
		if _, err := lengthOf(bad, 1); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestComplaint(t *testing.T) {
	tone := func(seconds, fade float64) []float32 {
		out := make([]float32, int((seconds+0.5)*sampleRate)) // half a second of silence at the end
		for i := range int(seconds * sampleRate) {
			left := seconds - float64(i)/sampleRate
			out[i] = float32(0.4 * math.Sin(float64(i)/20) * min(1, left/max(fade, 1e-9)))
		}
		return out
	}
	for _, tt := range []struct {
		name string
		pcm  []float32
		want string
	}{
		{"fades out", tone(1, 0.3), ""},
		{"stops", tone(1, 0), "suddenly"},
		{"silent", make([]float32, sampleRate), "silent"},
		{"nothing", nil, "silent"},
	} {
		if got := complaint(tt.pcm); !strings.Contains(got, tt.want) || tt.want == "" && got != "" {
			t.Errorf("%s: got %q", tt.name, got)
		}
	}
}

func choose(variant, language, voice string) core.Choice {
	return core.Choice{Variant: variant, Language: language, Voice: voice}
}

func TestVoicesAreInFiles(t *testing.T) {
	spec := enginetest.Spec(t, "supertonic")
	needed := spec.Needed(choose("small", "fr", "F1"))
	has := func(path string) bool {
		return slices.ContainsFunc(needed, func(f core.File) bool { return f.Path == path })
	}
	for _, v := range spec.Voices {
		if !has("voices/" + v.ID + ".json") {
			t.Errorf("%s is not downloaded with every choice, so it could not be mixed", v.ID)
		}
	}
	for _, path := range []string{"LICENSE", "small/MODIFICATIONS.md", "small/THIRD_PARTY_NOTICES.md"} {
		if !has(path) {
			t.Errorf("%s must come with the model", path)
		}
	}
}

func TestCharactersMatchTheModel(t *testing.T) {
	spec := enginetest.Spec(t, "supertonic")
	x, err := readIndexer(enginetest.Options(t, spec, choose("small", "en", "M1")))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(x, numbers()) {
		t.Error("characters.bin is out of date. See characters.go for how to make it")
	}
}

// TestSound compares with what onnxruntime gives in Python for the same text and
// noise.
func TestSound(t *testing.T) {
	spec := enginetest.Spec(t, "supertonic")
	for _, r := range readJSON[[]struct {
		Variant, Language, Voice, Text string
		Seed                           int64
		Steps, Speed, RMS              float64
		Tokens, Samples                int
	}](t, "testdata/sound.json") {
		t.Run(r.Variant+"/"+r.Voice, func(t *testing.T) {
			choice := choose(r.Variant, r.Language, r.Voice)
			in := enginetest.Input(spec, choice, r.Text)
			in.Seed, in.Settings["steps"], in.Settings["speed"] = r.Seed, r.Steps, r.Speed
			pcm, trace := enginetest.Speak(t, enginetest.Load(t, spec, choice), in)
			if trace.Tokens != r.Tokens || len(trace.Notes) > 0 {
				t.Errorf("unexpected trace %+v", trace)
			}
			if len(pcm) != r.Samples {
				t.Fatalf("%d samples, want %d", len(pcm), r.Samples)
			}
			if rms := level(pcm); math.Abs(rms/r.RMS-1) > 0.02 {
				t.Errorf("rms %v, want %v", rms, r.RMS)
			}
		})
	}
}

func TestRequests(t *testing.T) {
	spec := enginetest.Spec(t, "supertonic")
	choice := choose("small", "en", "M1")
	e := enginetest.Load(t, spec, choice)
	speak := func(change func(*core.Input)) ([]float32, core.Trace, error) {
		in := enginetest.Input(spec, choice, "Hello there.")
		in.Settings["steps"] = 5
		change(&in)
		var pcm []float32
		trace, err := e.Speak(t.Context(), in, func(p []float32) error { pcm = append(pcm, p...); return nil })
		return pcm, trace, err
	}
	for name, change := range map[string]func(*core.Input){
		"voice":        func(in *core.Input) { in.Voice = "gone" },
		"path":         func(in *core.Input) { in.Voice = "../voices/M1" },
		"language":     func(in *core.Input) { in.Language = "zh" },
		"mixed voice":  func(in *core.Input) { in.Blend = []core.VoiceMix{{Voice: "gone", Weight: 1}} },
		"mixed weight": func(in *core.Input) { in.Blend = []core.VoiceMix{{Voice: "M1"}} },
	} {
		pcm, _, err := speak(change)
		var forPeople *core.UserError
		if !errors.As(err, &forPeople) || len(pcm) > 0 {
			t.Errorf("wrong %s: got %v and %d samples", name, err, len(pcm))
		}
	}
	for name, change := range map[string]func(*core.Input){
		"steps": func(in *core.Input) { in.Settings["steps"] = 0 },
		"speed": func(in *core.Input) { in.Settings["speed"] = 0 },
	} {
		if _, _, err := speak(change); err == nil {
			t.Errorf("wrong %s: no error", name)
		}
	}
	for _, text := range []string{" ... ", "Ⴀ", ""} {
		pcm, trace, err := speak(func(in *core.Input) { in.Spans = []core.Span{{Text: text}} })
		if err != nil || len(pcm) > 0 || len(trace.Notes) == 0 {
			t.Errorf("nothing to say in %q: %d samples, %+v, %v", text, len(pcm), trace, err)
		}
	}

	plain, _, err := speak(func(*core.Input) {})
	if err != nil {
		t.Fatal(err)
	}
	if again, _, _ := speak(func(*core.Input) {}); !slices.Equal(again, plain) {
		t.Error("the same seed gave another sound")
	}
	if other, _, _ := speak(func(in *core.Input) { in.Seed = 1 }); len(other) != len(plain) || slices.Equal(other, plain) {
		t.Error("another seed must give another sound of the same length")
	}
	alone := func(in *core.Input) { in.Blend = []core.VoiceMix{{Voice: "M1", Weight: 3}} }
	if same, _, _ := speak(alone); !slices.Equal(same, plain) {
		t.Error("a mix of one voice is not that voice")
	}
	raw := func(in *core.Input) { in.Settings["prepare"], in.Spans = 0, []core.Span{{Text: "One #2 [three]"}} }
	if _, trace, err := speak(raw); err != nil || trace.Sent != "<en>One 2 three</en>" {
		t.Errorf("text as it is: got %q, %v", trace.Sent, err)
	}
}

func TestStops(t *testing.T) {
	spec := enginetest.Spec(t, "supertonic")
	choice := choose("full", "en", "M1")
	text := strings.Repeat("The train was late again and she bought a coffee. ", 5)
	enginetest.Stops(t, enginetest.Load(t, spec, choice), enginetest.Input(spec, choice, text))
}

// TestLaugh checks that the words around a laugh stay complete. A recogniser
// writes laughter as "ha ha" or not at all.
func TestLaugh(t *testing.T) {
	spec := enginetest.Spec(t, "supertonic")
	choice := choose("small", "en", "M2")
	in := enginetest.Input(spec, choice, "")
	in.Spans = []core.Span{{Text: "We finally got home after midnight "}, {Tag: "<laugh>"}, {Text: ". Then the whole story started again."}}
	pcm, trace := enginetest.Speak(t, enginetest.Load(t, spec, choice), in)
	if n := strings.Count(trace.Sent, "\n"); n != 2 {
		t.Errorf("want 3 parts, got %q", trace.Sent)
	}
	if wrong := enginetest.WordErrors(t, pcm, sampleRate, "We finally got home after midnight. Then the whole story started again.", "en"); wrong > 0.35 {
		t.Errorf("%.0f%% of the words are wrong", wrong*100)
	}
}

func TestSpeech(t *testing.T) {
	const swearing = "That was a damn good fucking joke, you lucky bastard. Holy shit, I laughed my ass off."
	spec := enginetest.Spec(t, "supertonic")
	for _, tt := range []struct {
		variant, language, voice, text string
		most                           float64 // share of wrong words
	}{
		{"small", "en", "M1", swearing, 0.05},
		{"full", "en", "F5", swearing, 0.05},
		{"small", "de", "F1", "Schöne Grüße aus München, wir hoffen, dass es Ihnen gut geht.", 0.1},
		{"small", "ko", "M3", "오늘은 날씨가 아주 좋아서 공원에 산책하러 갑니다.", 0.15},
		{"small", "und", "F2", "Сегодня прекрасная погода, поэтому мы идём гулять в парк.", 0.15},
	} {
		t.Run(tt.variant+"/"+tt.language, func(t *testing.T) {
			choice := choose(tt.variant, tt.language, tt.voice)
			pcm, _ := enginetest.Speak(t, enginetest.Load(t, spec, choice), enginetest.Input(spec, choice, tt.text))
			code := map[string]string{"und": "ru"}[tt.language]
			if wrong := enginetest.WordErrors(t, pcm, sampleRate, tt.text, cmp.Or(code, tt.language)); wrong > tt.most {
				t.Errorf("%.0f%% of the words are wrong", wrong*100)
			}
		})
	}
}
