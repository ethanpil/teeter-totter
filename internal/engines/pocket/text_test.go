package pocket

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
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

func loadTokenizer(t *testing.T, file string) *tokenizer {
	t.Helper()
	tk, err := readTokenizer(file)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

// usual are the rules that all bundles share.
var usual = textRules{Capitalize: true, EndWithMark: true, TokensPerPart: 50, MinSpeechFrames: 6}

// TestText compares with the makers' Python code. Two tokenizers are part of
// testdata, and the others are only there with the models.
func TestText(t *testing.T) {
	g := readJSON[struct {
		Bundles map[string]struct {
			Replace      map[string]string `json:"replace_characters"`
			NoSemicolons bool              `json:"remove_semicolons"`
			Cases        []struct {
				Text   string
				RawIDs []int64 `json:"raw_ids"`
				Chunks []struct {
					Chunk, Prepared string
					IDs             []int64
					Tail            int `json:"frames_after_eos"`
				}
			}
		}
	}](t, "testdata/text.json")
	spec := enginetest.Spec(t, "pocket")
	for name, b := range g.Bundles {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join("testdata/tokenizers", name+".model")
			if _, err := os.Stat(file); err != nil {
				if file, err = enginekit.OnlyFile(enginetest.Options(t, spec, choiceOf(spec, name)), "tokenizer.model"); err != nil {
					t.Fatal(err)
				}
			}
			tk := loadTokenizer(t, file)
			rules := usual
			rules.Replace, rules.NoSemicolons = b.Replace, b.NoSemicolons
			for _, c := range b.Cases {
				if ids := tk.encode(c.Text); !slices.Equal(ids, c.RawIDs) {
					t.Errorf("%q:\n got %v\nwant %v", c.Text, ids, c.RawIDs)
				}
				var want []string
				for _, k := range c.Chunks {
					want = append(want, k.Chunk)
					prepared := rules.prepare(k.Chunk)
					if prepared != k.Prepared || tail(prepared) != k.Tail || !slices.Equal(tk.encode(prepared), k.IDs) {
						t.Errorf("%q: got %q with a tail of %d, want %q with %d", k.Chunk, prepared, tail(prepared), k.Prepared, k.Tail)
					}
				}
				if got := rules.split(c.Text, tk, 50); !slices.Equal(got, want) {
					t.Errorf("%q:\n got %q\nwant %q", c.Text, got, want)
				}
			}
		})
	}
}

func TestLongTextIsCut(t *testing.T) {
	tk := loadTokenizer(t, "testdata/tokenizers/english_2026-10.model")
	for _, text := range []string{
		strings.Repeat("and then the ferry left without them ", 40),
		"See https://example.org/" + strings.Repeat("abcdefghij", 60) + " for more.",
		strings.Repeat("日本語", 80),
	} {
		for _, limit := range []int{10, 50} {
			parts := usual.parts(text, tk, limit)
			for _, p := range parts {
				if n := len(tk.encode(p)); n > limit+1 { // one more for the space that the tokenizer puts in front
					t.Errorf("%d tokens in %q", n, p)
				}
			}
			squeeze := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }
			if got, want := squeeze(strings.Join(parts, "")), squeeze(usual.prepare(text)); got != want {
				t.Errorf("limit %d: got %q, want %q", limit, got, want)
			}
		}
	}
}

func TestPrepareSwitchedOff(t *testing.T) {
	tk := loadTokenizer(t, "testdata/tokenizers/french.model")
	if got := (&textRules{}).parts("«bonjour» : le monde", tk, 50); !slices.Equal(got, []string{"«bonjour» : le monde"}) {
		t.Errorf("got %q", got)
	}
}

func TestNothingToSay(t *testing.T) {
	tk := loadTokenizer(t, "testdata/tokenizers/french.model")
	rules := usual
	rules.Replace = map[string]string{"«": "", "»": ""}
	for _, text := range []string{"", "  \n ", "«»"} {
		if got := rules.parts(text, tk, 50); len(got) != 0 {
			t.Errorf("%q: got %q", text, got)
		}
	}
}

func TestDamagedTokenizer(t *testing.T) {
	good, err := os.ReadFile("testdata/tokenizers/french.model")
	if err != nil {
		t.Fatal(err)
	}
	for _, length := range []int{0, 1, 7, 100, 4000, len(good) - 100, len(good) - 1} {
		if _, err := parseTokenizer(good[:length]); err == nil {
			t.Errorf("cut to %d bytes: no error", length)
		}
	}
	if _, err := parseTokenizer([]byte("not a tokenizer at all")); err == nil {
		t.Error("no error")
	}
}

func TestUnsupported(t *testing.T) {
	spec := enginetest.Spec(t, "pocket")
	for _, c := range []struct{ language, text, want string }{
		{"en", "I paid $3.50 — \"really\"? 🙂", "🙂"},
		{"fr", "«Où êtes-vous»? 25 kiwis!", "25"},
		{"it", "Ho visto un hotel. Kiwi?", ""},
		{"de", "Größe & Café…", "&é"},
		{"es", "¿Cómo estás? ¡Bien!", ""},
		{"xx", "日本", ""},
	} {
		if got := string(unsupported(spec, core.Choice{Language: c.language}, c.text)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.language, got, c.want)
		}
	}
}

// TestCharacterLists checks the lists of the description against the files.
func TestCharacterLists(t *testing.T) {
	spec := enginetest.Spec(t, "pocket")
	lists := spec.Options["characters"].(map[string]any)
	for _, l := range spec.Languages {
		o := enginetest.Options(t, spec, core.Choice{Variant: "standard", Language: l.Code})
		m := &model{}
		if err := m.read(o); err != nil {
			t.Fatal(err)
		}
		var want []rune
		for r := rune(' ') + 1; r <= 0xffff; r++ {
			known := m.tokenizer.ordinary.Has(string(r))
			_, replaced := m.Replace[string(r)]
			if (known || replaced || r == ';' && m.NoSemicolons) && string(r) != space {
				want = append(want, r)
			}
		}
		got := []rune(lists[l.Code].(string))
		slices.Sort(got)
		if string(got) != string(want) {
			t.Errorf("%s: got\n%s\nwant\n%s", l.Code, string(got), string(want))
		}
	}
}
