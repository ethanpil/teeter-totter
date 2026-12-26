package text

import (
	"slices"
	"testing"
	"unicode/utf16"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func TestParse(t *testing.T) {
	known := []string{"laugh", "clear throat"}
	tests := []struct {
		src  string
		want []Item
	}{
		{"", nil},
		{"plain", []Item{{Kind: KindText, Source: "plain"}}},
		{"a [laugh] b", []Item{{Kind: KindText, Source: "a "}, {Kind: KindTag, Source: "[laugh]", Tag: "laugh"}, {Kind: KindText, Source: " b"}}},
		{"<Laughs>", []Item{{Kind: KindTag, Source: "<Laughs>", Tag: "laugh"}}},
		{"[clear_throat]", []Item{{Kind: KindTag, Source: "[clear_throat]", Tag: "clear throat"}}},
		{"[pause 1s]", []Item{{Kind: KindPause, Source: "[pause 1s]", Seconds: 1}}},
		{"[pause 500ms]", []Item{{Kind: KindPause, Source: "[pause 500ms]", Seconds: 0.5}}},
		{"[pause: 1,5 sec]", []Item{{Kind: KindPause, Source: "[pause: 1,5 sec]", Seconds: 1.5}}},
		{"[Pause]", []Item{{Kind: KindPause, Source: "[Pause]", Seconds: 0.5}}},
		{`<break time="2s"/>`, []Item{{Kind: KindPause, Source: `<break time="2s"/>`, Seconds: 2}}},
		{`<break strength="strong"/>`, []Item{{Kind: KindPause, Source: `<break strength="strong"/>`, Seconds: 1}}},
		{`<break strength='weak' time="2s" />`, []Item{{Kind: KindPause, Source: `<break strength='weak' time="2s" />`, Seconds: 2}}},
		{"<break strength=none>", []Item{{Kind: KindPause, Source: "<break strength=none>", Seconds: MinPause}}},
		{"<breakfast>", []Item{{Kind: KindText, Source: "<breakfast>"}}},
		{"[break a leg]", []Item{{Kind: KindText, Source: "[break a leg]"}}},
		{"[pause soon]", []Item{{Kind: KindText, Source: "[pause soon]"}}},
		{"[pauses]", []Item{{Kind: KindText, Source: "[pauses]"}}},
		{"[tomato](/təˈmɑːtoʊ/)", []Item{{Kind: KindPhonetic, Source: "[tomato](/təˈmɑːtoʊ/)", Word: "tomato", IPA: "təˈmɑːtoʊ"}}},
		{"[word](//)", []Item{{Kind: KindText, Source: "[word](//)"}}},
		{"[music]", []Item{{Kind: KindText, Source: "[music]"}}},
		{"[[laugh]]", []Item{{Kind: KindText, Source: "["}, {Kind: KindTag, Source: "[laugh]", Tag: "laugh"}, {Kind: KindText, Source: "]"}}},
		{"[laugh\n]", []Item{{Kind: KindText, Source: "[laugh\n]"}}},
		{"a < b > c", []Item{{Kind: KindText, Source: "a < b > c"}}},
	}
	for _, tt := range tests {
		got := Parse(tt.src, known)
		if len(got) != len(tt.want) {
			t.Errorf("Parse(%q) = %+v, want %+v", tt.src, got, tt.want)
			continue
		}
		for i, w := range tt.want {
			g := got[i]
			if g.Kind != w.Kind || g.Source != w.Source || g.Tag != w.Tag || g.Seconds != w.Seconds || g.Word != w.Word || g.IPA != w.IPA {
				t.Errorf("Parse(%q)[%d] = %+v, want %+v", tt.src, i, g, w)
			}
		}
	}
}

func TestParseOffsetsAreUTF16(t *testing.T) {
	src := "😀 é 你好 [laugh] 👍🏽 [pause 1s] end"
	units := utf16.Encode([]rune(src))
	for _, it := range Parse(src, []string{"laugh"}) {
		if got := string(utf16.Decode(units[it.Start:it.End])); got != it.Source {
			t.Errorf("units %d to %d are %q, want %q", it.Start, it.End, got, it.Source)
		}
	}
}

func TestKnownTagsKeepsTheSpellingOfTheModel(t *testing.T) {
	spec := &core.ModelSpec{Tags: []core.Tag{{ID: "clear_throat", Text: "[clear throat]"}, {ID: "burp", Text: "<burp>"}}}
	items := Parse("[clear throat][burp]", KnownTags(spec))
	if len(items) != 2 || items[0].Tag != "clear_throat" || items[1].Tag != "burp" {
		t.Errorf("got %+v", items)
	}
}

func TestTagNames(t *testing.T) {
	spec := &core.ModelSpec{Tags: []core.Tag{{ID: "laugh", Text: "[laugh]", Tested: true}, {ID: "clear_throat", Text: "[clear throat]"}}}
	names := TagNames(spec)
	for name, want := range map[string]bool{
		"laugh": true, "laughs": true, "laughter": true, "clear throat": true, "clears throat": true,
		"giggles": true,  // laugh stands in
		"cough":   false, // clear throat is not known to work, so it does not stand in
		"sigh":    false,
	} {
		if slices.Contains(names, name) != want {
			t.Errorf("%s: want %v in %q", name, want, names)
		}
	}
	if names := TagNames(&core.ModelSpec{}); len(names) > 0 {
		t.Errorf("a model without tags has %q", names)
	}
}

func TestClosestTag(t *testing.T) {
	tests := []struct{ name, want string }{
		{"lagh", "laugh"}, {"laguh", "laugh"}, {"couhg", "cough"}, {"clear throt", "clear throat"}, {"chuckel", "chuckle"},
		{"music", ""}, {"sic", ""}, {"a", ""}, {"note to self", ""},
	}
	for _, tt := range tests {
		if got := closestTag(tt.name, commonTags); got != tt.want {
			t.Errorf("closestTag(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}
