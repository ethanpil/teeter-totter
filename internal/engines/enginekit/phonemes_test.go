package enginekit

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/bundle"
	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/espeak"
)

// spell stands in for espeak-ng: letters stay as they are, and like espeak-ng it
// drops a mark that has no word before it.
func spell(text string) ([]Sentence, error) {
	var out []Sentence
	for part := range strings.SplitAfterSeq(text, ".") {
		word := strings.TrimSpace(part)
		if strings.Trim(word, ".") != "" {
			out = append(out, Sentence{word, strings.HasSuffix(word, ".")})
		}
	}
	return out, nil
}

func TestJoin(t *testing.T) {
	text := func(s string) core.Span { return core.Span{Text: s} }
	ipa := func(s string) core.Span { return core.Span{IPA: s, Word: "word"} }
	tests := []struct {
		name  string
		spans []core.Span
		want  []Sentence
	}{
		{"nothing", nil, nil},
		{"text", []core.Span{text("one. two")}, []Sentence{{"one.", true}, {"two", false}}},
		{"in the middle", []core.Span{text("a "), ipa("x"), text(" b.")}, []Sentence{{"a x b.", true}}},
		{"no spaces", []core.Span{text("a-"), ipa("x"), text("b")}, []Sentence{{"a-xb", false}}},
		{"mark after", []core.Span{ipa("x"), text(". Next")}, []Sentence{{"x.", true}, {"Next", false}}},
		{"mark after a quotation mark", []core.Span{ipa("x"), text(`”, and`)}, []Sentence{{"x, and", false}}},
		{"only a mark after", []core.Span{ipa("x"), text("?")}, []Sentence{{"x?", true}}},
		{"danda after", []core.Span{ipa("x"), text("।")}, []Sentence{{"x。", true}}},
		{"comma inside a number", []core.Span{ipa("x"), text(",5")}, []Sentence{{"x,5", false}}},
		{"after a finished sentence", []core.Span{text("one. "), ipa("x")}, []Sentence{{"one.", true}, {"x", false}}},
		{"two in a row", []core.Span{ipa("x"), text(" "), ipa("y")}, []Sentence{{"x y", false}}},
		{"tag between", []core.Span{ipa("x"), {Tag: "[laugh]"}, text(" b")}, []Sentence{{"x b", false}}},
	}
	for _, tt := range tests {
		got, err := Join(tt.spans, spell)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v %v, want %+v", tt.name, got, err, tt.want)
		}
	}
}

func TestJoinError(t *testing.T) {
	bad := errors.New("bad")
	_, err := Join([]core.Span{{Text: "a"}}, func(string) ([]Sentence, error) { return nil, bad })
	if !errors.Is(err, bad) {
		t.Errorf("got %v", err)
	}
}

func TestEspeak(t *testing.T) {
	if _, err := bundle.Data(espeak.DataName); err != nil {
		t.Skip("run scripts/native.sh first: ", err)
	}
	if err := espeak.Init(""); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		voice, text string
		want        []Sentence
	}{
		{"en-us", "", nil},
		{"en-us", "...", []Sentence{{"", false}}},
		{"en-us", "Hello, world. Yes", []Sentence{{"həlˈoʊ, wˈɜːld.", true}, {"jˈɛs", false}}},
		{"en-us", "a\n\nb.", []Sentence{{"ˈeɪ", true}, {"bˈiː.", true}}},
		{"en-us", "cafe\u0301", []Sentence{{"kæfˈeɪ", false}}},
		{"hi", "नमस्ते।", []Sentence{{"nəmˈʌsteː。", true}}},
		{"cmn", "你好，再见！", []Sentence{{"ni2χˈɑu2， tsˈai5 tɕˈiɛ5n！", true}}},
	}
	for _, tt := range tests {
		got, err := Espeak(tt.voice, tt.text)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s %q: got %+v %v, want %+v", tt.voice, tt.text, got, err, tt.want)
		}
	}
}

func TestCleanIPA(t *testing.T) {
	tests := map[string]string{
		"təmˈɑːtoʊ":      "təmˈɑːtoʊ",
		" /tə.'mɑ:.toʊ/": "təˈmɑːtoʊ",
		"t͡ʃiːz":         "tʃiːz",
		"g(ə)ləʊ.":       "ɡələʊ.",
		"bɹˈuːs. wˈeɪn":  "bɹˈuːs. wˈeɪn",
		"//":             "",
	}
	for in, want := range tests {
		if got := CleanIPA(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestUnknownToEspeak(t *testing.T) {
	tests := []struct{ language, text, want string }{
		{"en-US", "naïve ﬁne π “x” — 5 € ½ ★ 😀 e\u0301", ""},
		{"en-US", "你好你 привет", "你好привет"},
		{"en-US", "１Ａ١१", "１Ａ١१"},
		{"en-US", "𝓗𝐰 Ⓗ ʜə ª", "𝓗𝐰Ⓗʜ"},
		{"ru-RU", "привет ok 한", "한"},
		{"ar-JO", "مرحبا ١٢ ۱", ""},
		{"hi-IN", "नमस्ते १। ক", "ক"},
		{"zh-CN", "你好，ok かな", "かな"},
		{"", "a я", "я"},
	}
	for _, tt := range tests {
		if got := string(UnknownToEspeak(tt.language, tt.text)); got != tt.want {
			t.Errorf("%s %q: got %q, want %q", tt.language, tt.text, got, tt.want)
		}
	}
}
