package espeak

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/bundle"
)

// initData loads the data built by scripts/native.sh.
func initData(t testing.TB) string {
	t.Helper()
	dir, err := bundle.Data(DataName)
	if err != nil {
		t.Skip("run scripts/native.sh first: ", err)
	}
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

type golden map[string][]struct {
	Text    string
	Clauses []struct {
		IPA, Mark string
		End       bool
	}
	Sentences []string
}

func load(t testing.TB) golden {
	b, err := os.ReadFile("testdata/ipa.json")
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

func check(t *testing.T, g golden) {
	for v, list := range g {
		for _, x := range list {
			c, err := Phonemize(v, x.Text, Options{})
			if err != nil || len(c) != len(x.Clauses) {
				t.Errorf("%s %q: %v %v", v, x.Text, c, err)
				continue
			}
			for i, w := range x.Clauses {
				if c[i].IPA != w.IPA || c[i].Terminator.Mark() != w.Mark || c[i].Terminator.EndsSentence() != w.End {
					t.Errorf("%s %q clause %d: got %+v want %+v", v, x.Text, i, c[i], w)
				}
			}
			if s := Sentences(c); !reflect.DeepEqual(s, x.Sentences) {
				t.Errorf("%s %q: got %q want %q", v, x.Text, s, x.Sentences)
			}
		}
	}
}

func TestGolden(t *testing.T) {
	initData(t)
	if err := Init(t.TempDir()); err == nil {
		t.Fatal("empty data folder accepted")
	}
	check(t, load(t))
}

func TestEdges(t *testing.T) {
	initData(t)
	if _, err := Phonemize("nope", "x", Options{}); err == nil {
		t.Error("unknown voice accepted")
	}
	for _, s := range []string{"", "  \n", "\x00", "\xff\xfe", "🙂", "...", strings.Repeat("word ", 5000), strings.Repeat("x", 20000), "[[həˈləʊ]] <b>x</b> &amp;"} {
		if _, err := Phonemize("en-us", s, Options{}); err != nil {
			t.Errorf("%.20q: %v", s, err)
		}
	}
	a, err1 := Phonemize("fr-fr", "Bonjour", Options{})
	b, err2 := Phonemize("fr", "Bonjour", Options{})
	if err1 != nil || err2 != nil || !reflect.DeepEqual(a, b) {
		t.Error("fr-fr alias", a, b, err1, err2)
	}
}

func TestOptions(t *testing.T) {
	initData(t)
	for _, c := range []struct {
		opt  Options
		want string
	}{
		{Options{}, "tʃˈɛɹ dʒˈɔɪ"},
		{Options{Tie: '^'}, "t^ʃˈɛ^ɹ d^ʒˈɔ^ɪ"},
		{Options{Separator: '_'}, "tʃ_ˈɛɹ dʒ_ˈɔɪ"},
	} {
		got, err := Phonemize("en-us", "chair joy", c.opt)
		if err != nil || len(got) != 1 || got[0].IPA != c.want {
			t.Errorf("%+v: got %+v, %v; want %q", c.opt, got, err, c.want)
		}
	}
}

// Every installed language works except the four without a dictionary, and every
// espeak voice code used by the Piper voices exists.
func TestAllVoices(t *testing.T) {
	initData(t)
	v, err := Voices()
	if err != nil {
		t.Fatal(err)
	}
	var missing []string
	for _, x := range v {
		if _, err := Phonemize(x.Codes[0], "a 1", Options{}); err != nil {
			missing = append(missing, x.Codes[0])
		}
	}
	slices.Sort(missing)
	if !slices.Equal(missing, []string{"fo", "kaa", "ps", "xex"}) {
		t.Error("unusable voices:", missing)
	}
	for _, c := range strings.Fields("af ar bg bn ca cmn cs cy da de el en en-gb-x-rp en-us es es-419 et eu fa fi fr gu he hi hu hy id is it ja ka kk kn ko ku lb lt lv ml mr nb ne nl pl pt pt-br ro ru si sk sl sq sr sv sw ta te th tr tt uk ur vi zh") {
		if _, err := Phonemize(c, "a 1", Options{}); err != nil {
			t.Error(c, err)
		}
	}
}

// A data directory with non-ASCII characters and spaces, and a reload.
func TestUnicodePathAndReload(t *testing.T) {
	data := initData(t)
	dir := filepath.Join(t.TempDir(), "José Müller 文档", DataName)
	if err := os.CopyFS(dir, os.DirFS(data)); err != nil {
		t.Fatal(err)
	}
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	check(t, load(t))
	initData(t) // leave the temporary folder before it is removed
	check(t, load(t))
}

func TestConcurrent(t *testing.T) {
	initData(t)
	g := load(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { check(t, g) })
	}
	wg.Wait()
}

func BenchmarkPhonemize(b *testing.B) {
	initData(b)
	for b.Loop() {
		if _, err := Phonemize("en-us", "The quick brown fox jumps over the lazy dog, and then it sleeps.", Options{}); err != nil {
			b.Fatal(err)
		}
	}
}
