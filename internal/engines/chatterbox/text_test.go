package chatterbox

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func readJSON[T any](t *testing.T, file string) T {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func testTokenizer(t *testing.T) *tokenizer {
	t.Helper()
	tok, err := readTokenizer("testdata/tokenizer.json")
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestText(t *testing.T) {
	tok := testTokenizer(t)
	for _, c := range readJSON[[]struct {
		Text, Sent string
		IDs        []int64
	}](t, "testdata/text.json") {
		if got := tok.read(c.Text, true); got.words != c.Sent || !slices.Equal(got.ids, c.IDs) {
			t.Errorf("%q: got %q %v, want %q %v", c.Text, got.words, got.ids, c.Sent, c.IDs)
		}
	}
}

func TestLimits(t *testing.T) {
	for _, c := range []struct {
		name string
		s    settings
		t    text
		want limits
	}{
		{"words", settings{shortest: 1, longest: 1}, text{letters: 100}, limits{least: 90, most: 380}},
		{"numbers", settings{shortest: 1, longest: 1}, text{letters: 10, digits: 4}, limits{least: 9, most: 150}},
		{"tags", settings{shortest: 1, longest: 1}, text{letters: 20, tags: 5}, limits{least: 58, most: 390}},
		{"no least", settings{longest: 1}, text{letters: 20, tags: 5}, limits{most: 390}},
		{"other shares", settings{shortest: 1.5, longest: 0.5, unstick: true}, text{letters: 100, tags: 1}, limits{least: 147, most: 215, unstick: true}},
	} {
		if got := c.s.limits(c.t); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestTextAsTyped(t *testing.T) {
	const typed = "  it’s: so "
	if got := testTokenizer(t).read(typed, false); got.words != typed {
		t.Errorf("sent %q", got.words)
	}
}

func TestCounts(t *testing.T) {
	tok := testTokenizer(t)
	for _, c := range []struct {
		text          string
		letters, tags int
		speakable     bool
	}{
		{"", 0, 0, false},
		{" \n ", 0, 0, false},
		{"...", 0, 0, false},
		{"[laugh]", 0, 1, true},
		{"[clear throat][gasp]", 0, 2, true},
		{"[Laugh]", 5, 0, true}, // is read out
		{"42", 2, 0, true},
		{"Go on, then!", 10, 0, true},
		{"日本", 2, 0, false},
		{"😀", 0, 0, false},
	} {
		if got := tok.read(c.text, true); got.letters != c.letters || got.tags != c.tags || got.speakable() != c.speakable {
			t.Errorf("%q: %d letters, %d tags, speakable %v", c.text, got.letters, got.tags, got.speakable())
		}
	}
}

func TestUnsupported(t *testing.T) {
	for text, want := range map[string]string{
		"Café, naïve? 100 % “sure” 😀": "", "Привет Bob, привет": "Приветп", "日本 and 日": "日本",
	} {
		if got := string(unsupported(nil, core.Choice{Language: "en"}, text)); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestDamagedTokenizer(t *testing.T) {
	good, err := os.ReadFile("testdata/tokenizer.json")
	if err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{
		"empty":           "",
		"no vocabulary":   "{}",
		"cut":             string(good[:len(good)/2]),
		"missing piece":   strings.Replace(string(good), `"Ġthe":`, `"x":`, 1),
		"missing letters": strings.Replace(string(good), `"!":0,`, "", 1),
	} {
		if _, err := parseTokenizer([]byte(bad)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func FuzzText(f *testing.F) {
	for _, s := range []string{"", "Hello [laugh] you", "]] [", "\xff\xfe 日本", "a  b\n\n c'll"} {
		f.Add(s)
	}
	b, err := os.ReadFile("testdata/tokenizer.json")
	if err != nil {
		f.Fatal(err)
	}
	tok, err := parseTokenizer(b)
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, s string) {
		tok.read(s, true)
		if got := tok.read(s, false); (len(got.ids) == 0) != (s == "") {
			t.Errorf("%q: %d numbers", s, len(got.ids))
		}
	})
}
