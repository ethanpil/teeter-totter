package piper

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/bundle"
	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
	"github.com/ethanpil/teeter-totter/internal/espeak"
)

func readJSON[T any](t *testing.T, name string) T {
	t.Helper()
	var v T
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// frontendOnly returns a voice that can do everything except make sound.
func frontendOnly(t *testing.T, name string) *voice {
	t.Helper()
	if _, err := bundle.Data(espeak.DataName); err != nil {
		t.Skip("run scripts/native.sh first: ", err)
	}
	c, err := readConfig(filepath.Join("testdata", name+".onnx.json"))
	if err != nil {
		t.Fatal(err)
	}
	v := &voice{id: name, config: c}
	if err := v.openFrontend(t.Context(), core.LoadOptions{}, ""); err != nil {
		t.Fatal(err)
	}
	return v
}

var rawBlock = regexp.MustCompile(`\[\[.*?\]\]`)

// spansOf understands Piper's own way to type phonemes.
func spansOf(text string) []core.Span {
	var out []core.Span
	for text != "" {
		at := rawBlock.FindStringIndex(text)
		if at == nil {
			return append(out, core.Span{Text: text})
		}
		if at[0] > 0 {
			out = append(out, core.Span{Text: text[:at[0]]})
		}
		out = append(out, core.Span{IPA: strings.Trim(text[at[0]:at[1]], "[] "), Word: "word"})
		text = text[at[1]:]
	}
	return out
}

type goldenSentence struct {
	Phonemes string
	IDs      []int64
}

// TestPhonemes compares with piper1-gpl 1.9.2, except for what this package does
// better on purpose.
func TestPhonemes(t *testing.T) {
	better := map[string][2]string{ // text: old, new end of the last sentence
		"I am the [[ bˈætmæn ]] not [[bɹˈuːs wˈeɪn]].": {"wˈeɪn", "wˈeɪn."},  // the full stop was lost
		"Привіт, як справи?":                           {"Привіт", "привіт"}, // Piper has no sound for П
		"नमस्ते, आप कैसे हैं? आज मौसम अच्छा है।":       {"hɛː", "hɛː."},      // the danda was lost
	}
	for _, g := range readJSON[[]struct {
		Voice, Text string
		Sentences   []goldenSentence
	}](t, "phonemes.json") {
		v := frontendOnly(t, g.Voice)
		r, err := readSpans(t.Context(), v.frontend, v.spans(spansOf(g.Text)))
		if err != nil {
			t.Errorf("%s %q: %v", g.Voice, g.Text, err)
			continue
		}
		got := []goldenSentence{}
		for _, s := range r.sentences {
			phonemes := v.config.marks(s.Phonemes)
			ids, _ := v.config.ids(phonemes)
			got = append(got, goldenSentence{phonemes, ids})
		}
		if change, ok := better[g.Text]; ok {
			last := &g.Sentences[len(g.Sentences)-1]
			last.Phonemes = strings.Replace(last.Phonemes, change[0], change[1], 1)
			last.IDs, _ = v.config.ids(last.Phonemes)
		}
		if !reflect.DeepEqual(got, g.Sentences) {
			t.Errorf("%s %q:\n got %v\nwant %v", g.Voice, g.Text, got, g.Sentences)
		}
	}
}

func TestIDs(t *testing.T) {
	base := `"audio":{"sample_rate":16000},"espeak":{"voice":"x"},"phoneme_id_map":{"_":[0],"^":[1],"$":[2],"a":[3],"ɪ":[4],".":[5],"aɪ":[6],"?":[7]}`
	tests := []struct {
		name, extra, phonemes string
		want                  []int64
		missing               []string
	}{
		{"pads", ``, "a.", []int64{1, 0, 3, 0, 5, 0, 2}, nil},
		{"no clusters", ``, "aɪ", []int64{1, 0, 3, 0, 4, 0, 2}, nil},
		{"cluster", `,"vowel_clusters":[["a","ɪ"]]`, "aaɪ", []int64{1, 0, 3, 0, 6, 0, 2}, nil},
		{"cluster without an id", `,"vowel_clusters":[["a","a"]]`, "aa", []int64{1, 0, 3, 0, 3, 0, 2}, nil},
		{"unknown", ``, "xa", []int64{1, 0, 3, 0, 2}, []string{"x"}},
	}
	for _, tt := range tests {
		c, err := parseConfig([]byte("{" + base + tt.extra + "}"))
		if err != nil {
			t.Fatal(err)
		}
		got, missing := c.ids(tt.phonemes)
		if !reflect.DeepEqual(got, tt.want) || !reflect.DeepEqual(missing, tt.missing) {
			t.Errorf("%s: got %v %q, want %v %q", tt.name, got, missing, tt.want, tt.missing)
		}
	}
}

func TestMarks(t *testing.T) {
	tests := []struct{ kind, trained, phonemes, want string }{
		{kindEspeak, "", "a， b。", "a b"},
		{kindEspeak, ".", "a， b。", "a b."},
		{kindEspeak, "", "a, b!", "a, b!"},
		{kindHebrew, "", "a, b!", "a b"},
	}
	for _, tt := range tests {
		c := config{PhonemeType: tt.kind, PhonemeCounts: map[string]int64{tt.trained: 9}}
		if got := c.marks(tt.phonemes); got != tt.want {
			t.Errorf("%+v: got %q", tt, got)
		}
	}
}

func TestBadConfig(t *testing.T) {
	const ids = `"phoneme_id_map":{"_":[0],"^":[1],"$":[2]}`
	for name, text := range map[string]string{
		"not JSON":     `{`,
		"empty":        `{}`,
		"sample rate":  `{"audio":{"sample_rate":1},"espeak":{"voice":"en"},` + ids + `}`,
		"no ids":       `{"audio":{"sample_rate":16000},"espeak":{"voice":"en"}}`,
		"no voice":     `{"audio":{"sample_rate":16000},` + ids + `}`,
		"length scale": `{"audio":{"sample_rate":16000},"espeak":{"voice":"en"},"inference":{"length_scale":0},` + ids + `}`,
	} {
		if _, err := parseConfig([]byte(text)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSpans(t *testing.T) {
	word := func(ipa string) core.Span { return core.Span{IPA: ipa, Word: "word"} }
	tests := []struct {
		name, voice string
		in, want    []core.Span
	}{
		{"dictionary style", "en_US-lessac-medium", []core.Span{word("'gred͡ʒ.ər")}, []core.Span{word("ˈɡɹedʒəɹ")}},
		{"rolled r elsewhere", "es_ES-davefx-medium", []core.Span{word("'pero")}, []core.Span{word("ˈpero")}},
		{"nothing known", "en_US-lessac-medium", []core.Span{{Text: "A "}, word("你好"), {Text: ". B"}}, []core.Span{{Text: "A word. B"}}},
		{"letters", "uk_UA-ukrainian_tts-medium", []core.Span{word("pˈɑ"), {Text: "."}}, []core.Span{{Text: "word."}}},
	}
	for _, tt := range tests {
		if got := frontendOnly(t, tt.voice).spans(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestSplitSentences(t *testing.T) {
	tests := []struct {
		text string
		want []enginekit.Sentence
	}{
		{" \n ", nil},
		{"Так. Ні? ну", []enginekit.Sentence{{Phonemes: "Так.", Ended: true}, {Phonemes: "Ні?", Ended: true}, {Phonemes: "ну"}}},
		{"3.5 м\nдва  три", []enginekit.Sentence{{Phonemes: "3.5 м", Ended: true}, {Phonemes: "два три"}}},
	}
	for _, tt := range tests {
		if got := splitSentences(tt.text); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%q: got %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestEncode(t *testing.T) {
	v := frontendOnly(t, "uk_UA-ukrainian_tts-medium")
	r, err := readSpans(t.Context(), v.frontend, []core.Span{{Text: "П’ять. - — ! Так ok"}})
	if err != nil {
		t.Fatal(err)
	}
	sentences, trace := v.encode(r)
	want := core.Trace{
		Sent:     "п'ять. - — ! так ok",
		Phonemes: "п'ять.\nтак ok",
		Tokens:   26,
		Notes:    []string{"Left out, because this voice does not know these sounds: k o"},
	}
	if len(sentences) != 2 || !reflect.DeepEqual(trace, want) {
		t.Errorf("got %d sentences, %+v", len(sentences), trace)
	}

	sentences, trace = v.encode(reading{text: "..."})
	if len(sentences) != 0 || len(trace.Notes) != 1 {
		t.Errorf("nothing to say: got %v %+v", sentences, trace)
	}
}

func TestUnsupported(t *testing.T) {
	kind, ok := core.EngineByName("piper")
	if !ok {
		t.Fatal("not registered")
	}
	spec := enginetest.Spec(t, "piper")
	const lada, letters = "uk_UA-lada-medium", "uk_UA-ukrainian_tts-medium"
	for _, tt := range []struct{ language, voice, text, want string }{
		{"en-US", "", "héllo 你", "你"},
		{"he-IL", "", "שלום 你 5.", "你"},
		{"uk-UA", lada, "У 2024 році 5 % від Google.", ""},
		{"uk-UA", letters, "У 2024 році 5 % $ від Google. Ы", "2045%$GogleЫ"},
		{"uk-UA", letters, "«П’ять» їжаків — це… ґанок (ще й ёлка); так-то!", ""},
	} {
		if got := string(kind.Unsupported(spec, core.Choice{Language: tt.language, Voice: tt.voice}, tt.text)); got != tt.want {
			t.Errorf("%s %s: got %q, want %q", tt.language, tt.voice, got, tt.want)
		}
	}

	// The description of the voice must fit what the voice was trained on.
	known := spec.Voice(letters).Options["letters"].(string)
	for symbol := range frontendOnly(t, letters).config.PhonemeIDs {
		if special := strings.Contains(symbolPad+symbolStart+symbolEnd, symbol); strings.Contains(known, symbol) == special {
			t.Errorf("%q: missing in the description, or there by mistake", symbol)
		}
	}
}
