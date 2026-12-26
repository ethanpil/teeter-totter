package text

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func TestAutoFilename(t *testing.T) {
	tests := []struct{ model, voice, text, want string }{
		{"Kokoro 82M", "Heart", "Hello there, how are you doing today my friend?", "Kokoro 82M - Heart - Hello there, how are you doing"},
		{"Piper", "Lessac", "[laugh] **Bold** <b>start</b>: [tomato](/təˈmɑːtoʊ/)", "Piper - Lessac - Bold start tomato"},
		{"Kokoro 82M", "Heart", "The old lighthouse keeper's daughter lit a lamp.", "Kokoro 82M - Heart - The old lighthouse keeper's daughter lit"},
		{"Kokoro 82M", "Heart", "Yesterday the old lighthouse keeper's daughter lit a lamp.", "Kokoro 82M - Heart - Yesterday the old lighthouse keeper's"},
		{"Piper", "", "What/why?", "Piper - What/why"},
		{"Piper", "Huayan", "今天天气很好。", "Piper - Huayan - 今天天气很好"},
		{"Piper", "Amy", "...", "Piper - Amy"},
		{"", "", "", ""},
	}
	for _, tt := range tests {
		if got := AutoFilename(tt.model, tt.voice, tt.text); got != tt.want {
			t.Errorf("AutoFilename(%q, %q, %q) = %q, want %q", tt.model, tt.voice, tt.text, got, tt.want)
		}
	}
	if got := AutoFilename("M", "V", strings.Repeat("天", 5000)); len([]rune(got)) > 60 {
		t.Errorf("too long: %q", got)
	}
}

func TestDecode(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"UTF-8", "h\u00e9llo\r\nyou\rthere\n", "h\u00e9llo\nyou\nthere\n"},
		{"UTF-8 with mark", "\xef\xbb\xbfhi", "hi"},
		{"UTF-16 little", "\xff\xfeh\x00\xe9\x00\x3d\xd8\x00\xde", "h\u00e9😀"},
		{"UTF-16 big", "\xfe\xff\x00h\x00\xe9", "h\u00e9"},
		{"UTF-16 without mark", "h\x00e\x00l\x00l\x00o\x00", "hello"},
		{"UTF-16 big without mark", "\x00h\x00e\x00l\x00l\x00o", "hello"},
		{"UTF-16 odd length", "\xff\xfeh\x00i", "h"},
		{"Windows", "caf\xe9 \x93quoted\x94 \x80 5", "café “quoted” € 5"},
	}
	for _, tt := range tests {
		got, err := Decode([]byte(tt.in))
		if err != nil || got != tt.want {
			t.Errorf("%s: got %q, %v, want %q", tt.name, got, err, tt.want)
		}
	}
	for _, binary := range []string{"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR", "\xff\xfe\x00\x00h\x00\x00\x00"} {
		var user *core.UserError
		if _, err := Decode([]byte(binary)); !errors.As(err, &user) {
			t.Errorf("Decode(%q): error %v, want one for people", binary, err)
		}
	}
}

func TestStripMarkdown(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"headings", "# Title #\n\nText\n\nOther\n=====\n\nMore", "Title\n\nText\n\nOther\n\nMore"},
		{"emphasis", "**bold** *it* __b__ ~~old~~ `code` 2 * 3", "bold it b old code 2 * 3"},
		{"links", "See [the site](https://x.y/z \"t\") and <https://a.b> or [ref][1].\n\n[1]: https://c.d", "See the site and https://a.b or ref."},
		{"picture", "![A cat](cat.png) sleeps", "A cat sleeps"},
		{"list", "- one\n- two\n  - three\n\n1. first\n2. second", "one\ntwo\nthree\n\nfirst\nsecond"},
		{"loose list", "- one\n\n- two\n", "one\n\ntwo"},
		{"tasks", "- [x] done\n- [ ] open", "done\nopen"},
		{"quote", "> She said\n> hello", "She said\nhello"},
		{"code", "Run:\n\n```sh\nls -l\n```\n\nDone", "Run:\n\nls -l\n\nDone"},
		{"table", "| Name | Age |\n|---|---|\n| Ann | 5 |\n| Bob | |\n", "Name, Age.\nAnn, 5.\nBob."},
		{"rule", "a\n\n---\n\nb", "a\n\nb"},
		{"HTML", "<div>\n<p>In a box</p>\n</div>\n\nA <em>word</em><!-- note --> &amp; more", "In a box\n\nA word & more"},
		{"comment", "Hello.\n\n<!--\nsecret note\n-->\n\nWorld.", "Hello.\n\nWorld."},
		{"last line of HTML", "<pre>\nfoo\nbar</pre>", "foo\nbar"},
		{"line breaks", "One<br>two<br/>\nthree\n\n- a<br>b\n- c", "One\ntwo\nthree\n\na\nb\nc"},
		{"break in a table", "| A |\n|---|\n| b<br>c |", "A.\nb c."},
		{"HTML in one line", "<p>One</p><p>Two</p>", "One\nTwo"},
		{"HTML table", "<table><tr><td>Name</td><td>Age</td></tr></table>", "Name\nAge"},
		{"HTML list", "<ul>\n  <li>a</li>\n  <li>b</li>\n</ul>\n\nc", "a\nb\n\nc"},
		{"tags inside a word", "H<sub>2</sub>O, w<b>or</b>d", "H2O, word"},
		{"front matter", "---\ntitle: x\ntags: [a]\n---\nBody", "Body"},
		{"front matter with lists", "---\n\"title\": x\ntags:\n  - a\n- b\n\n# note\nlast: y\n...\nBody", "Body"},
		{"front matter alone", "---\ntitle: x\n---", ""},
		{"text between rules", "---\nIt was a dark night.\n\nNobody came.\n\n---\n\nThen dawn.", "It was a dark night.\n\nNobody came.\n\nThen dawn."},
		{"text with a colon between rules", "---\nNote: read this.\n\nIt matters.\n\n---\nBody", "Note: read this.\n\nIt matters.\n\nBody"},
		{"a talk between rules", "---\nAnn: Hello there.\nBob: Hi.\n---\nThey left.", "Ann: Hello there.\nBob: Hi.\n\nThey left."},
		{"front matter with capitals", "---\nTitle: x\nAuthor: Me\n---\nBody", "Body"},
		{"address between rules", "---\nhttps://a.b\n\n---\nBody", "https://a.b\n\nBody"},
		{"footnote", "Text[^1] goes on.\n\n[^1]: The note.", "Text goes on.\n\nThe note."},
		{"escapes", `\*not bold\* \[x\]`, "*not bold* [x]"},
		{"our markup", "Hi [laugh] and <laugh> [pause 1s] [tomato](/təˈmɑːtoʊ/).", "Hi [laugh] and <laugh> [pause 1s] [tomato](/təˈmɑːtoʊ/)."},
		{"site link", "[About](/about/)", "About"},
		{"windows lines", "a\r\nb\r\n\r\nc", "a\nb\n\nc"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		if got := StripMarkdown(tt.in); got != tt.want {
			t.Errorf("%s:\n got %q\nwant %q", tt.name, got, tt.want)
		}
	}
}

// The expected lengths are measured clips from Piper and Kokoro.
func TestEstimateCountsSentencePauses(t *testing.T) {
	sections := Plan("We went to Mr. Bond. It was 5.30 pm. Was it closed? Yes [pause 1s] No.", Options{Language: "en-US", Tidy: true})
	without, with := Estimate(sections, "en-US", 1, 0), Estimate(sections, "en-US", 2, 2)
	// Four sentences share the first section, and the pause ends it.
	if got := with - without/2 - 0.5; math.Abs(got-6) > 0.3 {
		t.Errorf("%.2f s of pauses, want 6 s", got)
	}
}

func TestEstimate(t *testing.T) {
	const fox = "The quick brown fox jumps over the lazy dog. My sister bought seven fresh oranges at the market this morning."
	tests := []struct {
		name, src, language string
		speed, want         float64
	}{
		{"English", fox, "en-US", 1, 6.8},
		{"twice as fast", fox, "en-US", 2, 3.4},
		{"numbers", "It is 1,234,567.", "en-US", 1, 6},
		{"Chinese", "你好，今天天气很好。我们去公园吧！", "zh-CN", 1, 3.5},
		{"pause", "Yes. [pause 5s] No.", "en-US", 1, 6},
		{"nothing", "", "en-US", 1, 0},
		{"no speed", fox, "en-US", 0, 6.8},
	}
	for _, tt := range tests {
		sections := Plan(tt.src, Options{Language: tt.language, Tidy: true})
		if got := Estimate(sections, tt.language, tt.speed, 0); math.Abs(got-tt.want) > 0.25*tt.want {
			t.Errorf("%s: %.1f s, want about %.1f s", tt.name, got, tt.want)
		}
	}
}
