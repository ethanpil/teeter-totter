package hebrew

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/bundle"
	"github.com/ethanpil/teeter-totter/internal/ort"
)

func openModel(t *testing.T) *Frontend {
	t.Helper()
	path := filepath.Join(os.Getenv("TT_MODELS"), "OHF-Voice/piper1-gpl/src/piper_tts/hebrew/nakdimon.onnx")
	if _, err := os.Stat(path); os.Getenv("TT_MODELS") == "" || err != nil {
		t.Skip("the Nakdimon model is not in $TT_MODELS")
	}
	if _, err := bundle.Library(ort.LibraryName()); err != nil {
		t.Skip("run scripts/native.sh first: ", err)
	}
	f, err := Open(t.Context(), path, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	return f
}

func TestModel(t *testing.T) {
	f := openModel(t)
	cases, want := expected(t)
	for _, g := range cases {
		got, err := diacritize(t.Context(), f.model, g.Text)
		if err != nil {
			t.Fatal(err)
		}
		if got != g.Niqqud {
			t.Errorf("niqqud of %s\n got %s\nwant %s", g.Text, got, g.Niqqud)
		}
		list, err := f.Phonemes(t.Context(), g.Text)
		if err != nil {
			t.Fatal(err)
		}
		if got := spoken(list); got != want[g.Text] {
			t.Errorf("%s\n got %s\nwant %s", g.Text, got, want[g.Text])
		}
	}
}

func TestGeresh(t *testing.T) {
	f := openModel(t)
	const text = "ג'ירפה אכלה צ'יפס ליד הגראז'."
	apostrophe, err := f.Phonemes(t.Context(), text)
	if err != nil {
		t.Fatal(err)
	}
	real, err := f.Phonemes(t.Context(), strings.ReplaceAll(text, "'", string(geresh)))
	if err != nil {
		t.Fatal(err)
	}
	if a, b := spoken(apostrophe), spoken(real); a != b {
		t.Errorf("%s with an apostrophe, %s with a geresh", a, b)
	}
}

func TestPartlyPointed(t *testing.T) {
	f := openModel(t)
	const pointed = "רֶכֶב" // without its points the model chooses other vowels here
	list, err := f.Phonemes(t.Context(), "דני רכב\u00a0על "+pointed+" אדום")
	if err != nil {
		t.Fatal(err)
	}
	words := strings.Fields(list[0].Text)
	if len(words) != 5 || words[3] != pointed {
		t.Errorf("the points in the text were not kept: %q", words)
	}
	for _, w := range words {
		if needsNiqqud(w) {
			t.Errorf("%s has no niqqud", w)
		}
	}
}

func TestCancel(t *testing.T) {
	f := openModel(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.Phonemes(ctx, "שלום"); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	if _, err := Open(ctx, "x", 1); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestKeepNiqqud(t *testing.T) {
	got := keepNiqqud("אב גַּד\u00a0\u2003הו\n\tזח", "אָב גֶּד\u00a0\u2003הוּ\n\tזֶח")
	if want := "אָב גַּד\u00a0\u2003הוּ\n\tזֶח"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSentences(t *testing.T) {
	type s = Sentence
	for text, want := range map[string][]s{
		"":            nil,
		" \n\n ":      nil,
		"גַּם":        {{Text: "גַּם", Phonemes: []string{"g", "ˈ", "a", "m"}}},
		"גַּם.":       {{Text: "גַּם.", Phonemes: []string{"g", "ˈ", "a", "m"}, Ended: true}},
		"(\"גַּם?\")": {{Text: "(\"גַּם?\")", Phonemes: []string{"g", "ˈ", "a", "m"}, Ended: true}},
		"!":           {{Text: "!", Ended: true}},
		// no gap where a word is left out, and the word is reported
		"מִי ב-TV – פֹּה\r\nמָה": {
			{Text: "מִי ב-TV – פֹּה", Phonemes: []string{"m", "ˈ", "i", " ", "p", "ˈ", "o"}, Skipped: []string{"ב-TV"}, Ended: true},
			{Text: "מָה", Phonemes: []string{"m", "ˈ", "a"}},
		},
	} {
		got := sentences(text)
		if !slices.EqualFunc(got, want, func(a, b s) bool {
			return a.Text == b.Text && a.Ended == b.Ended && slices.Equal(a.Phonemes, b.Phonemes) && slices.Equal(a.Skipped, b.Skipped)
		}) {
			t.Errorf("%q\n got %+v\nwant %+v", text, got, want)
		}
	}
}

func TestClean(t *testing.T) {
	// a presentation form, a cantillation mark, a direction mark
	if got, want := clean("\uFB2A\u05D1\u0596\u200F"), "\u05E9\u05C1\u05D1"; got != want {
		t.Errorf("got %+q, want %+q", got, want)
	}
}

func TestUnsupported(t *testing.T) {
	for text, want := range map[string]string{
		"": "",
		"שָׁלוֹם, מה \"שלומך\"? (טוב)!": "",
		"צה״ל ג׳ירפה תל־אביב – כן…":     "",
		"יש 25 שקלים, 3.5% או ₪1,250":   "",
		"Hello, hello":                  "Heloh",
		"MP3 & 😀 x² + % жא":             "MP3&😀x²+%ж",
	} {
		if got := string(Unsupported(text)); got != want {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}
}
