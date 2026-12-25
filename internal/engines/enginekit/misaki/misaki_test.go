package misaki

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func TestSpans(t *testing.T) {
	startEspeak(t)
	for _, c := range []struct {
		name, language string
		spans          []core.Span
		want           string
	}{
		{"nothing", "en-us", nil, ""},
		{"only marks", "en-us", []core.Span{{Text: " ... "}}, "..."},
		{"ordinary IPA", "en-us", []core.Span{{Text: "I like "}, {Word: "tomato", IPA: "/təˈmeɪtoʊ/"}, {Text: "."}}, "ˌI lˈIk təˈmAtO."},
		{"IPA in British English", "en-gb", []core.Span{{Word: "tomato", IPA: "təˈmɑːtəʊ"}}, "təˈmɑːtQ"},
		{"British IPA in American English", "en-us", []core.Span{{Word: "bird", IPA: "bɜːd"}}, "bɜɹd"},
		{"misaki's letters stay", "en-us", []core.Span{{Word: "cake", IPA: "kˈAk"}}, "kˈAk"},
		{"a sound after 'the'", "en-us", []core.Span{{Text: "the "}, {Word: "apple", IPA: "ˈæpəl"}}, "ði ˈæpəl"},
		{"IPA inside Spanish", "es", []core.Span{{Text: "hola "}, {Word: "x", IPA: "ˈtaɪ"}, {Text: " mundo."}}, "ˈola ˈtI mˈundo."},
		{"tags are not spoken", "en-us", []core.Span{{Text: "Hi"}, {Tag: "<laugh>"}}, "hˈI"},
		{"line breaks", "de", []core.Span{{Text: "Ja.\n\nNein."}}, "jˈɑː. nˈIn."},
		{"decimal comma", "de", []core.Span{{Text: "3,5"}}, "drˈI kɔmɑː fˈʏnf"},
		{"a lone accent", "en-us", []core.Span{{Text: "\u0301 a\u0301"}}, "ə"},
	} {
		got, err := phonemizer(t, c.language, Kitten).Phonemes(c.spans)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if got.Phonemes != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got.Phonemes, c.want)
		}
	}
}

func TestLetterWords(t *testing.T) {
	startEspeak(t)
	for text, want := range map[string]string{
		"It was 5 AM.":         "ˌɪt wʌz fˈIv ˌAˈɛm.",
		"In 500 AD.":           "ɪn fˈIvhˈʌndɹɪd ˌAdˈi.",
		"The US Army.":         "ðə jˌuˈɛs ˈɑɹmi.",
		"The US's IT team.":    "ðə jˌuˈɛsᵻz ˌItˈi tˈim.",
		"My ID and their IDs.": "mˌI ˌIdˈi ænd ðɛɹ ˌIdˈiz.",
		"I AM here.":           "ˌI ˈæm hˈɪɹ.",
		"DO IT NOW.":           "dˈu ˈɪt nˈW.",
		"It is up to us.":      "ˌɪt ɪz ˌʌp tʊ ˌʌs.",
	} {
		got, err := phonemizer(t, "en-us", Kokoro).Phonemes([]core.Span{{Text: text}})
		if err != nil || got.Phonemes != want {
			t.Errorf("%s: got %q, want %q %v", text, got.Phonemes, want, err)
		}
	}
}

func TestDroppedAndGuessed(t *testing.T) {
	startEspeak(t)
	got, err := phonemizer(t, "en-us", Kokoro).Phonemes([]core.Span{
		{Text: "Zyntriq and Zyntriq met "}, {Word: "x", IPA: "ʘaʘ"}, {Text: "."},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Guessed, []string{"Zyntriq"}) || got.Dropped != "ʘ" {
		t.Errorf("guessed %q, dropped %q", got.Guessed, got.Dropped)
	}
}

func TestUnknownLanguage(t *testing.T) {
	startEspeak(t)
	if _, err := phonemizer(t, "xx", Kokoro).Phonemes([]core.Span{{Text: "hello"}}); err == nil {
		t.Error("no error for a language that espeak-ng does not have")
	}
}

func TestSplit(t *testing.T) {
	for _, c := range []struct {
		in    string
		limit int
		want  []string
	}{
		{"", 10, nil},
		{"  ", 10, nil},
		{"abc. def.", 9, []string{"abc. def."}},
		{"abc. def. ghi.", 9, []string{"abc. def.", "ghi."}},
		{"aaa, bbb ccc. d", 9, []string{"aaa,", "bbb ccc.", "d"}},
		{"ˈaˈaˈa", 4, []string{"ˈaˈa", "ˈa"}},
	} {
		if got := Split(c.in, c.limit); !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestUnsupported(t *testing.T) {
	for _, c := range []struct{ language, text, want string }{
		{"en-us", "Hello, “world” (café) 1.5 – 2; it's fine? #1 & 50% ~", "#&%"},
		{"en-gb", "жук 漢 ＋", "жук漢＋"},
		{"ru", "Привет, world 5 € अ", "अ€"},
		{"hi", "नमस्ते world Я", "Я"},
		{"de", "5 € / ３", "３/"},
	} {
		if got := string(Unsupported(c.language, c.text)); got != c.want {
			t.Errorf("%s %q: got %q, want %q", c.language, c.text, got, c.want)
		}
	}
}

func TestSilentSymbols(t *testing.T) {
	startEspeak(t)
	for language, listed := range silentSymbols {
		for _, c := range "$%&+<=>@¢£¥§©®°±¼½¾×÷€₹₽→←∞≈≠≤≥√∑#*/\\‰№" {
			ipa, err := espeakWord(language, "a "+string(c)+" b")
			if err != nil {
				t.Fatal(err)
			}
			silent := len(strings.Fields(ipa)) == 2 // only "a" and "b"
			if silent != strings.ContainsRune(listed, c) {
				t.Errorf("%s: %c gives %q", language, c, ipa)
			}
		}
	}
}

func TestLongTokenIsQuick(t *testing.T) {
	startEspeak(t)
	p := phonemizer(t, "en-us", Kokoro)
	start := time.Now()
	for _, s := range []string{strings.Repeat("a-", 1000), strings.Repeat("a1", 1000), strings.Repeat("aB", 1000), strings.Repeat("U.", 1000)} {
		if _, err := p.Phonemes([]core.Span{{Text: s}}); err != nil {
			t.Fatal(err)
		}
	}
	if spent := time.Since(start); spent > 10*time.Second {
		t.Errorf("took %v", spent)
	}
}

func FuzzPhonemes(f *testing.F) {
	for _, s := range []string{"Hello, world.", "U.S. A4-size iPhone's", "a,.b 1,2.3", "-_/'’‘.", "é́ß\x00", "İ’s ed ing s'"} {
		f.Add(s)
	}
	e, err := newEnglish(false)
	if err != nil {
		f.Fatal(err)
	}
	e.speak = func(string) (string, error) { return "x", nil }
	f.Fuzz(func(t *testing.T, s string) {
		if _, _, err := e.phonemes([]core.Span{{Text: s}, {Word: s, IPA: s}}); err != nil {
			t.Fatal(err)
		}
		Split(s, 5)
		splitMarks(s)
	})
}
