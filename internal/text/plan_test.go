package text

import (
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func testSpec() *core.ModelSpec {
	return &core.ModelSpec{
		Name:         "Test model",
		Chunk:        core.Chunk{Target: 100, Max: 160, Gap: 0.2},
		Tags:         []core.Tag{{ID: "laugh", Text: "<laugh>", Tested: true}, {ID: "breath", Text: "<breath>"}},
		Capabilities: core.Capabilities{Phonemes: true},
	}
}

func testOptions() Options { return Options{Spec: testSpec(), Language: "en-US", Tidy: true} }

func TestPlanSpans(t *testing.T) {
	noPhonemes := testOptions()
	noPhonemes.Spec.Capabilities.Phonemes = false
	raw := testOptions()
	raw.Tidy = false
	keep := testOptions()
	keep.KeepTags = true
	tests := []struct {
		name, src string
		o         Options
		want      []core.Span
	}{
		{"plain", "Hello there.", testOptions(), []core.Span{{Text: "Hello there."}}},
		{"full stop added", "Hello there", testOptions(), []core.Span{{Text: "Hello there."}}},
		{"own form of a tag", "Well [laugh] yes.", testOptions(), []core.Span{{Text: "Well "}, {Tag: "<laugh>"}, {Text: " yes."}}},
		{"stand-in", "Well [chuckle] yes.", testOptions(), []core.Span{{Text: "Well "}, {Tag: "<laugh>"}, {Text: " yes."}}},
		{"tag left out", "Well [cough], yes.", testOptions(), []core.Span{{Text: "Well, yes."}}},
		{"tag at the end", "Funny. [laugh]", testOptions(), []core.Span{{Text: "Funny. "}, {Tag: "<laugh>"}}},
		{"phonetic", "A [tomato](/təˈmɑːtoʊ/).", testOptions(), []core.Span{{Text: "A "}, {IPA: "təˈmɑːtoʊ", Word: "tomato"}, {Text: "."}}},
		{"phonetic not supported", "A [tomato](/təˈmɑːtoʊ/).", noPhonemes, []core.Span{{Text: "A tomato."}}},
		{"other brackets", "It was [very] odd.", testOptions(), []core.Span{{Text: "It was very odd."}}},
		{"tidying off", "It was [very] $5, **ok**.", raw, []core.Span{{Text: "It was [very] $5, **ok**."}}},
		{"nothing changed", "One\nzero\u200bwidth  “two” — ( x ).  And\n\tthree", raw, []core.Span{{Text: "One\nzero\u200bwidth  “two” — ( x ).  And\n\tthree"}}},
		{"tags still converted", "a[chuckle]b [cough] c", raw, []core.Span{{Text: "a"}, {Tag: "<laugh>"}, {Text: "b c"}}},
		{"tags kept", "Well [cough] yes [laugh].", keep, []core.Span{{Text: "Well [cough] yes [laugh]."}}},
		{"lines", "Milk\nEggs", testOptions(), []core.Span{{Text: "Milk. Eggs."}}},
		{"closing quote", "He said “yes”\nI left", testOptions(), []core.Span{{Text: `He said "yes". I left.`}}},
	}
	for _, tt := range tests {
		got := Plan(tt.src, tt.o)
		if len(got) != 1 || !reflect.DeepEqual(got[0].Spans, tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestPlanPauses(t *testing.T) {
	type silence struct {
		text          string
		before, after float64
	}
	tests := []struct {
		src  string
		want []silence
	}{
		{"I think [pause 1s] that is right.", []silence{{"I think,", 0, 1}, {"that is right.", 0, 0}}},
		{"[pause 2s] Hello. [pause 500ms]", []silence{{"Hello.", 2, 0.5}}},
		{"One. [pause 1s] [pause 1s] Two.", []silence{{"One.", 0, 2}, {"Two.", 0, 0}}},
		{"One. [pause 90s] Two.", []silence{{"One.", 0, 60}, {"Two.", 0, 0}}},
		{"One.\n[pause 1s]\n---\n[pause 1s]\nTwo.", []silence{{"One.", 0, 2}, {"Two.", 0, 0}}},
		{"[pause 1s]", nil},
		{strings.Repeat("Word ", 10) + "end.\n\nNext part.", []silence{{strings.Repeat("Word ", 10) + "end.", 0, 0.4}, {"Next part.", 0, 0}}},
	}
	for _, tt := range tests {
		var got []silence
		for _, s := range Plan(tt.src, testOptions()) {
			got = append(got, silence{s.Text(), s.PauseBefore, s.PauseAfter})
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%q: got %+v, want %+v", tt.src, got, tt.want)
		}
	}
}

func TestPlanNothingToSay(t *testing.T) {
	for _, src := range []string{"", "  \n ", "...", "- - -", "😀", "[cough]", "***\n\n---"} {
		if got := Plan(src, testOptions()); got != nil {
			t.Errorf("Plan(%q) = %+v, want nothing", src, got)
		}
	}
}

func TestPlanSizes(t *testing.T) {
	sentence := "This is a sentence of about sixty characters, more or less. "
	clause := "and then, after a while, the whole group walked on along the river "
	tests := []struct {
		name, src, language string
	}{
		{"sentences", strings.Repeat(sentence, 20), "en-US"},
		{"one sentence with commas", strings.Repeat(clause, 20), "en-US"},
		{"no punctuation", strings.Repeat("word and ", 200), "en-US"},
		{"one long word", strings.Repeat("abcdefghij", 100), "en-US"},
		{"two long words", strings.Repeat("a", 700) + ", " + strings.Repeat("b", 300), "en-US"},
		{"numbers that grow", strings.Repeat("123456789 ", 60), "en-US"},
		{"long address", "https://example.com/" + strings.Repeat("some-long-path/", 40) + " now.", "en-US"},
		{"Chinese", strings.Repeat("今天天气很好我们去公园吧", 60), "zh-CN"},
		{"accents", strings.Repeat("e\u0301\u0302", 500), "fr-FR"},
		{"phonetic", strings.Repeat("[tomato](/təˈmɑːtoʊ/)", 100), "en-US"},
	}
	for _, tt := range tests {
		o := testOptions()
		o.Language = tt.language
		sections := Plan(tt.src, o)
		if len(sections) < 2 {
			t.Errorf("%s: only %d sections", tt.name, len(sections))
		}
		for i, s := range sections {
			if n := utf8.RuneCountInString(s.Text()); n > o.Spec.Chunk.Max || n != s.Characters {
				t.Errorf("%s: section %d has %d characters (says %d), limit %d: %q", tt.name, i, n, s.Characters, o.Spec.Chunk.Max, s.Text())
			}
			if n := len(sections); i < n-1 && s.Characters < 25 {
				t.Errorf("%s: section %d of %d is tiny: %q", tt.name, i, n, s.Text())
			}
		}
	}
}

func TestPlanShorterForOneLanguage(t *testing.T) {
	o := testOptions()
	o.Spec.Languages = []core.Language{{Code: "ko", ChunkMax: 50}, {Code: "de"}}
	src := strings.Repeat("One two three four five six. ", 10)
	for language, want := range map[string]int{"ko": 50, "de": 160} {
		o.Language = language
		longest := 0
		for _, s := range Plan(src, o) {
			longest = max(longest, len(core.Input{Spans: s.Spans}.Text()))
		}
		if longest > want || longest < want/2 {
			t.Errorf("%s: the longest section has %d letters, want at most %d", language, longest, want)
		}
	}
}

func TestPlanKeepsParagraphsTogether(t *testing.T) {
	src := strings.TrimSpace(strings.Repeat("This paragraph has forty characters now.\n\n", 4))
	o := testOptions()
	apart := len(Plan(src, o))
	o.FewSections = true
	if got := len(Plan(src, o)); apart != 4 || got != 2 {
		t.Errorf("%d sections, and %d with paragraphs together", apart, got)
	}
}

func TestPlanCutsAtClauses(t *testing.T) {
	src := strings.Repeat("the first part goes on for a while without a stop, ", 6) + "and that was it."
	for _, s := range Plan(src, testOptions()) {
		if text := s.Text(); !strings.HasSuffix(text, ",") && !strings.HasSuffix(text, ".") || !strings.HasPrefix(text, "the") && !strings.HasPrefix(text, "and") {
			t.Errorf("cut inside a clause: %q", text)
		}
	}
}

func TestPlanDoesNotCutBehindShortForms(t *testing.T) {
	long := "When the whole family came together after the winter they had, for reasons that nobody could explain, decided to invite "
	for _, name := range []string{"Dr. Smith", "Mr. Bennet", "the U.S. government", "No. 5"} {
		for _, s := range Plan(long+name+" from the university hospital in the town where everything had begun so many years ago.", testOptions()) {
			if text := s.Text(); !strings.HasSuffix(text, ",") && !strings.HasSuffix(text, "ago.") {
				t.Errorf("cut behind %q", text)
			}
		}
	}
}

func TestPlanSource(t *testing.T) {
	src := "😀 First sentence, which is long enough to stand on its own here.\r\n\r\nSecond “part” [pause 1s] with é and 你好 at the end."
	units := utf16.Encode([]rune(src))
	last := 0
	for _, s := range Plan(src, testOptions()) {
		if got := string(utf16.Decode(units[s.Start:s.End])); got != s.Source {
			t.Errorf("offsets give %q, source is %q", got, s.Source)
		}
		if s.Start < last {
			t.Errorf("sections overlap at %d", s.Start)
		}
		last = s.End
	}
}

func TestLongTextIsQuick(t *testing.T) {
	for _, s := range []string{"![picture](data:image/png;base64," + strings.Repeat("iVBORw0KGgo/AAAA+NSUhEUgA", 6000) + ")", strings.Repeat("1,2,", 40_000), strings.Repeat("a. ", 27_000)} {
		start := time.Now()
		Plan(s, testOptions())
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%.40q: %v", s, d)
		}
	}
}

func TestPlanWithoutSpec(t *testing.T) {
	if got := Plan("Hello [laugh] there.", Options{Tidy: true}); len(got) != 1 || got[0].Text() != "Hello there." {
		t.Errorf("got %+v", got)
	}
}

func TestPronunciations(t *testing.T) {
	list := []core.Pronunciation{
		{Word: "Siobhan", Say: "shiv-awn"},
		{Word: "New York", Say: "noo york"},
		{Word: "New", Say: "noo"},
		{Word: "US", Say: "you ess"},
		{Word: "GIF", Say: "jif", IPA: "/dʒɪf/"},
		{Word: "C++", Say: "see plus plus"},
		{Word: "Wien", Say: "veen", Language: "de"},
		{Word: "schedule", Say: "shed-yool", Language: "en-GB"},
		{Word: "route", Say: "root", Language: "en"},
		{Word: "tidy5", Say: "50% off"},
		{Word: "empty"},
	}
	tests := []struct{ src, want string }{
		{"SIOBHAN's hat and Siobhan.", "shiv-awn's hat and shiv-awn."},
		{"New York is new.", "noo york is noo."},
		{"Tell us about the US.", "Tell us about the you ess."},
		{"I use C++ daily.", "I use see plus plus daily."},
		{"Renewed, newt.", "Renewed, newt."},
		{"Wien schedule route.", "Wien schedule root."},
		{"Try tidy5 now.", "Try 50% off now."},
		{"An empty box.", "An empty box."},
	}
	o := testOptions()
	o.Pronunciations = list
	for _, tt := range tests {
		got := Plan(tt.src, o)
		if len(got) != 1 || got[0].Text() != tt.want {
			t.Errorf("%q: got %q, want %q", tt.src, Preview(got), tt.want)
		}
	}

	want := []core.Span{{Text: "A "}, {IPA: "dʒɪf", Word: "GIF"}, {Text: " file."}}
	if got := Plan("A GIF file.", o); !reflect.DeepEqual(got[0].Spans, want) {
		t.Errorf("with phonemes: got %+v, want %+v", got[0].Spans, want)
	}
	o.Spec.Capabilities.Phonemes = false
	if got := Preview(Plan("A GIF file.", o)); got != "A jif file." {
		t.Errorf("without phonemes: got %q", got)
	}
}

// A word with a pronunciation must not change how its neighbours are read.
func TestPronunciationsKeepTheirNeighbours(t *testing.T) {
	listed := testOptions()
	listed.Pronunciations = []core.Pronunciation{{Word: "Siobhan", Say: "shiv-awn"}, {Word: "24/7", Say: "all day"}}
	raw := listed
	raw.Tidy = false
	french := listed
	french.Language = "fr"
	for _, c := range []struct {
		src  string
		o    Options
		want string
	}{
		{"Ask Dr. Siobhan Murphy about it.", listed, "Ask Doctor shiv-awn Murphy about it."},
		{"We met St. Siobhan there.", listed, "We met Saint shiv-awn there."},
		{"At 5 p.m. Siobhan left.", listed, "At five PM shiv-awn left."},
		{"Siobhan II is open 24/7, 5 km away.", listed, "shiv-awn two is open all day, five kilometers away."},
		{"SIOBHAN SAID NO", listed, "shiv-awn said no."},
		{"Qq and qq met **Siobhan**.", listed, "Qq and qq met shiv-awn."},
		{"Dr. Siobhan, *ok*", raw, "Dr. shiv-awn, *ok*"},
		{"Bonjour *Siobhan* !", french, "Bonjour shiv-awn!"},
	} {
		if got := Preview(Plan(c.src, c.o)); got != c.want {
			t.Errorf("%q: got %q, want %q", c.src, got, c.want)
		}
	}
	want := []core.Span{{Text: "Ask Doctor "}, {IPA: "ʃɪˈvɔːn", Word: "Siobhan"}, {Text: " now."}}
	if got := Plan("Ask Dr. [Siobhan](/ʃɪˈvɔːn/) now.", testOptions()); !reflect.DeepEqual(got[0].Spans, want) {
		t.Errorf("typed: got %+v, want %+v", got[0].Spans, want)
	}
}

func TestPhoneticEndings(t *testing.T) {
	o := testOptions()
	o.Pronunciations = []core.Pronunciation{{Word: "Yosemite", IPA: "joʊˈsɛmɪti"}, {Word: "cache", IPA: "kæʃ"}}
	french := o
	french.Language = "fr"
	for _, c := range []struct {
		src       string
		o         Options
		word, ipa string
	}{
		{"[Wayne](/wˈeɪn/)'s car", o, "Wayne's", "wˈeɪnz"},
		{"[GIF](/dʒɪf/)s here", o, "GIFs", "dʒɪfs"},
		{"[GIF](/dʒɪf/) stays", o, "GIF", "dʒɪf"},
		{"[GIF](/dʒɪf/)super", o, "GIF", "dʒɪf"},
		{"Yosemite’s cliffs", o, "Yosemite's", "joʊˈsɛmɪtiz"},
		{"cache's size", o, "cache's", "kæʃɪz"},
		{"[Wayne](/wˈeɪn/)'s", french, "Wayne", "wˈeɪn"},
	} {
		if got := Plan(c.src, c.o)[0].Spans[0]; got.Word != c.word || got.IPA != c.ipa {
			t.Errorf("%q: got %+v, want %s as %s", c.src, got, c.word, c.ipa)
		}
	}
}

func TestLanguageFits(t *testing.T) {
	tests := []struct {
		voice, filter string
		want          bool
	}{
		{"en-US", "", true}, {"en-US", "en", true}, {"en-US", "en-US", true}, {"en-US", "en-GB", false},
		{"en", "en-GB", true}, {"en-US", "de", false}, {"en_US", "en-us", true}, {"cmn", "zh", true},
	}
	for _, tt := range tests {
		if got := newLanguage(tt.voice).fits(tt.filter); got != tt.want {
			t.Errorf("%q for a %q voice: got %v", tt.filter, tt.voice, got)
		}
	}
}

func TestPlanSpellsNumbers(t *testing.T) {
	needs := &core.ModelSpec{Options: map[string]any{"spellNumbers": true}, Chunk: core.Chunk{Target: 200, Max: 300}}
	for _, c := range []struct {
		name, language, text, want string
		spec                       *core.ModelSpec
		plain                      bool
	}{
		{"needed", "de", "Am 3. Mai kommen 25 Leute.", "Am dritten Mai kommen fünfundzwanzig Leute.", needs, false},
		{"tidying is off", "de", "25 Leute.", "25 Leute.", needs, true},
		{"the model reads digits", "de", "25 Leute.", "25 Leute.", &core.ModelSpec{}, false},
		{"English has its own rules", "en", "It costs $3.50.", "It costs three dollars and fifty cents.", needs, false},
	} {
		got := Preview(Plan(c.text, Options{Spec: c.spec, Language: c.language, Tidy: !c.plain}))
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
