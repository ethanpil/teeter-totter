package misaki

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/espeak"
)

func readJSON(t *testing.T, name string, v any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}

func startEspeak(t *testing.T) {
	t.Helper()
	if err := espeak.Init(""); err != nil {
		t.Fatal(err)
	}
}

func phonemizer(t *testing.T, language string, a *Alphabet) *Phonemizer {
	t.Helper()
	p, err := New(language, a)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

var phonetic = regexp.MustCompile(`\[([^\]]+)\]\(/([^/]+)/\)`)

// spans does what internal/text does with [word](/ipa/).
func spans(text string) []core.Span {
	var out []core.Span
	from := 0
	for _, m := range phonetic.FindAllStringSubmatchIndex(text, -1) {
		if m[0] > from {
			out = append(out, core.Span{Text: text[from:m[0]]})
		}
		out = append(out, core.Span{Word: text[m[2]:m[3]], IPA: text[m[4]:m[5]]})
		from = m[1]
	}
	if from < len(text) {
		out = append(out, core.Span{Text: text[from:]})
	}
	return out
}

// The files come from the Python reference (frontend.py in our research), with
// the same version of espeak-ng. Only the time of day differs on purpose: the
// reference says "am" for AM.
func TestEnglishGolden(t *testing.T) {
	startEspeak(t)
	letters := strings.NewReplacer("fˈIv ˈæm", "fˈIv ˌAˈɛm", "Ti ˈæm", "Ti ˌAˈɛm", "fˈIv ˈam", "fˈIv ˌAˈɛm", "ti ˈam", "ti ˌAˈɛm")
	for language, file := range map[string]string{accentUS: "g2p_en_us.json", accentGB: "g2p_en_gb.json"} {
		p := phonemizer(t, language, Kokoro)
		var cases []struct {
			Text, Phonemes string
			Guessed        []string `json:"espeak_words"`
		}
		readJSON(t, file, &cases)
		for _, c := range cases {
			got, err := p.Phonemes(spans(c.Text))
			if err != nil {
				t.Fatal(err)
			}
			if want := letters.Replace(c.Phonemes); got.Phonemes != want {
				t.Errorf("%s %q\n got %s\nwant %s", language, c.Text, got.Phonemes, want)
			}
			slices.Sort(c.Guessed)
			if want := slices.Compact(c.Guessed); !slices.Equal(got.Guessed, want) {
				t.Errorf("%s %q: guessed %q, want %q", language, c.Text, got.Guessed, want)
			}
		}
	}
}

func TestSplitGolden(t *testing.T) {
	var cases []struct {
		Phonemes string
		Limit    int
		Chunks   []string
	}
	readJSON(t, "split.json", &cases)
	for _, c := range cases {
		if got := Split(c.Phonemes, c.Limit); !slices.Equal(got, c.Chunks) {
			t.Errorf("limit %d:\n got %q\nwant %q", c.Limit, got, c.Chunks)
		}
	}
}

func TestOtherLanguagesGolden(t *testing.T) {
	startEspeak(t)
	var cases []struct{ Language, Text, Kokoro, Kitten string }
	readJSON(t, "g2p_espeak.json", &cases)
	for _, c := range cases {
		check := func(want string, a *Alphabet) {
			got, err := phonemizer(t, c.Language, a).Phonemes(spans(c.Text))
			if err != nil {
				t.Fatal(err)
			}
			if want != "" && got.Phonemes != want {
				t.Errorf("%s %q\n got %s\nwant %s", c.Language, c.Text, got.Phonemes, want)
			}
		}
		check(c.Kokoro, Kokoro)
		check(c.Kitten, Kitten)
	}
}
