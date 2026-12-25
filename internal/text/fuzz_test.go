package text

import (
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
)

var fuzzSeeds = []string{
	"", "Hello, world.", "One. Two! Three? [laugh] <sigh> [pause 1s] [word](/ipa/)", "a\r\nb\n\nc\td",
	"$5-10, 3/4, 12:30pm, 2024-03-15, +1 800 555 0199, v1.2.3, 5'10\", 1,234.5%", "Dr. J. K. Smith, Ph.D., e.g. U.S.",
	"😀👍🏽 é e\u0301 \u200b\u00ad", "你好。今天「很好」！", "यह एक है। كيف؟", "**b** _i_ `c` [l](http://x.y/z) <b>x</b> &amp; |a|b|",
	"[[[[", "]]]]", "<<<<", "[laugh", "$", "-$", "1/", "1/2/", "/ / /", "'90s", "#", "@", "N°8", "US$", "Mon-", "5.", ".5", "...",
	"HELLO THERE BIG WORLD I'M HERE", "Henry VIII Part I", strings.Repeat("word ", 300), strings.Repeat("字", 700), strings.Repeat("9", 500),
	"\xff\xfe bad \x80 bytes", "⁻", "x⁻", "10⁻³", "a.m", "5 a", "5 p.", "1 1/", "5:0", "5:00 a.",
}

func fuzzOptions(language string, tidy bool) Options {
	return Options{Language: language, Tidy: tidy,
		Spec: &core.ModelSpec{Chunk: core.Chunk{Target: 60, Max: 90, Gap: 0.1}, Tags: []core.Tag{{ID: "laugh", Text: "<laugh>"}}}}
}

// soon fails when work never ends, which the fuzzer itself does not notice.
func soon(t *testing.T, src string, work func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		work()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatalf("still busy with %q", src)
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		valid := strings.ToValidUTF8(src, "\uFFFD")
		units := utf16.Encode([]rune(valid))
		var joined strings.Builder
		at := 0
		for _, it := range Parse(src, KnownTags(nil)) {
			if it.Start != at || it.End <= it.Start || it.End > len(units) {
				t.Fatalf("item %+v does not follow %d", it, at)
			}
			if got := string(utf16.Decode(units[it.Start:it.End])); got != it.Source {
				t.Fatalf("offsets give %q, want %q", got, it.Source)
			}
			at = it.End
			joined.WriteString(it.Source)
		}
		if joined.String() != valid {
			t.Fatalf("items join to %q, want %q", joined.String(), valid)
		}
	})
}

func FuzzPlan(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s, "en-US", true)
		f.Add(s, "fr", true)
		f.Add(s, "zh-CN", false)
	}
	f.Fuzz(func(t *testing.T, src, language string, tidy bool) {
		o := fuzzOptions(language, tidy)
		var sections []Section
		soon(t, src, func() { sections = Plan(src, o) })
		valid := strings.ToValidUTF8(src, "\uFFFD")
		units := utf16.Encode([]rune(valid))
		for i, s := range sections {
			if s.Start < 0 || s.End < s.Start || s.End > len(units) || string(utf16.Decode(units[s.Start:s.End])) != s.Source {
				t.Fatalf("section %d has bad offsets: %+v", i, s)
			}
			if i > 0 && s.Start < sections[i-1].Start {
				t.Fatalf("section %d goes back", i)
			}
			if s.Characters > o.Spec.Chunk.Max || s.Characters != utf8.RuneCountInString(s.Text()) {
				t.Fatalf("section %d has %d characters: %q", i, s.Characters, s.Text())
			}
			if !utf8.ValidString(s.Text()) {
				t.Fatalf("section %d is not valid UTF-8", i)
			}
		}
		if !tidy {
			checkNothingLost(t, valid, sections)
			for i, s := range sections {
				if items := Parse(s.Source, KnownTags(o.Spec)); len(items) == 1 && items[0].Kind == KindText &&
					utf8.RuneCountInString(s.Source) <= o.Spec.Chunk.Max && s.Text() != s.Source {
					t.Fatalf("section %d was changed: %q became %q", i, s.Source, s.Text())
				}
			}
		}
	})
}

// checkNothingLost compares all letters and digits, in order. With tidying off
// only markup may change.
func checkNothingLost(t *testing.T, src string, sections []Section) {
	t.Helper()
	var typed strings.Builder
	for _, it := range Parse(src, KnownTags(nil)) {
		switch it.Kind {
		case KindText:
			typed.WriteString(it.Source)
		case KindPhonetic:
			typed.WriteString(it.Word)
		case KindTag, KindPause: // spoken as a sound or not at all
		}
		typed.WriteByte('\n')
	}
	var spoken strings.Builder
	for _, s := range sections {
		for _, span := range s.Spans {
			spoken.WriteString(span.Text + span.Word)
		}
	}
	if got, want := wordRunes(spoken.String()), wordRunes(typed.String()); got != want {
		t.Fatalf("letters changed:\n got %q\nwant %q", got, want)
	}
}

func wordRunes(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, cleanHidden(s))
}

func FuzzCheck(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s, true)
		f.Add(s, false)
	}
	f.Fuzz(func(t *testing.T, src string, tidy bool) {
		units := len(utf16.Encode([]rune(strings.ToValidUTF8(src, "\uFFFD"))))
		var issues []core.Issue
		soon(t, src, func() { issues = Check(src, fuzzOptions("en-US", tidy)) })
		for _, is := range issues {
			if is.Start < 0 || is.End < is.Start || is.End > units || is.Count < 1 || is.Message == "" {
				t.Fatalf("bad issue %+v", is)
			}
			for _, e := range is.More {
				if e.Start < is.End || e.End > units {
					t.Fatalf("bad place %+v in %+v", e, is)
				}
			}
		}
	})
}

func FuzzMarkdown(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) { StripMarkdown(src) })
}
