package hebrew

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// golden is what the official wheel makes of a text; see testdata/golden.py.
type golden struct {
	Text     string   `json:"text"`
	Niqqud   string   `json:"niqqud"`
	Phonemes []string `json:"phonemes"`
}

// upstream joins the phonemes the way this package does, without the double
// spaces of words that upstream lost.
func (g golden) upstream() string {
	return strings.Join(strings.Fields(strings.Join(g.Phonemes, " ")), " ")
}

// change is a text that this package reads differently on purpose.
type change struct {
	Text     string `json:"text"`
	Phonemes string `json:"phonemes"`
	Why      string `json:"why"`
}

func readJSON[T any](t *testing.T, path string) T {
	t.Helper()
	var v T
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// expected returns the golden cases and the phonemes that each text must get.
func expected(t *testing.T) ([]golden, map[string]string) {
	t.Helper()
	cases := readJSON[[]golden](t, "testdata/golden.json")
	want := map[string]string{}
	for _, g := range cases {
		want[g.Text] = g.upstream()
	}
	for _, c := range readJSON[[]change](t, "testdata/changes.json") {
		if up, ok := want[c.Text]; !ok || up == c.Phonemes || c.Why == "" {
			t.Errorf("changes.json has a needless entry: %s", c.Text)
		}
		want[c.Text] = c.Phonemes
	}
	return cases, want
}

// spoken joins the phonemes of all sentences.
func spoken(list []Sentence) string {
	var parts []string
	for _, s := range list {
		if len(s.Phonemes) > 0 {
			parts = append(parts, strings.Join(s.Phonemes, ""))
		}
	}
	return strings.Join(parts, " ")
}

// TestRules checks everything after the model, starting from upstream's niqqud.
func TestRules(t *testing.T) {
	cases, want := expected(t)
	same := 0
	for _, g := range cases {
		pointed := g.Niqqud
		if strings.ContainsFunc(g.Text, isNiqqud) {
			pointed = g.Text
		}
		if got := spoken(sentences(expandNumbers(clean(pointed)))); got != want[g.Text] {
			t.Errorf("%s (%s)\n got %s\nwant %s", g.Text, pointed, got, want[g.Text])
		}
		if want[g.Text] == g.upstream() {
			same++
		}
	}
	if same < 60 {
		t.Errorf("only %d texts are read exactly like upstream", same)
	}
}
