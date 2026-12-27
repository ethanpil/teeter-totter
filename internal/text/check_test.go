package text

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func checkOptions(language string, tidy bool) Options {
	o := testOptions()
	o.Language, o.Tidy = language, tidy
	o.Spec.Languages = []core.Language{{Code: "en-US", Name: "English (US)"}, {Code: "fr-FR", Name: "French"}}
	return o
}

// withFixes applies every edit of an issue.
func withFixes(src string, is core.Issue) string {
	edits := append([]core.Edit{{Start: is.Start, End: is.End, Replace: is.Replace}}, is.More...)
	units := []rune(src) // the tests with fixes stay inside the basic plane
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		units = append(units[:e.Start:e.Start], append([]rune(e.Replace), units[e.End:]...)...)
	}
	return string(units)
}

func TestCheckFindings(t *testing.T) {
	long := strings.Repeat("this goes on, and it also goes further, ", 6) + "until it ends."
	unpunctuated := strings.Repeat("we walk and talk and ", 15)
	tests := []struct {
		name, src, language string
		tidy                bool
		kind, message       string
		count               int
		fixed               string // text after the fix, or "" when there is none
	}{
		{"unsupported tag", "Well [cough] yes [cough] no.", "en-US", true, kindTag, "This model skips [cough]", 2, "Well  yes  no."},
		{"stand-in", "Well [chuckle] yes.", "en-US", true, kindTag, "[chuckle] becomes [laugh]", 1, ""},
		{"misspelled", "Well [lagh] yes.", "en-US", true, kindTag, "[lagh] isn't a sound tag", 1, "Well [laugh] yes."},
		{"never closed", "Well [laugh yes.", "en-US", true, kindTag, "Closing bracket missing", 1, "Well [laugh] yes."},
		{"never closed, not a tag", "Well [what yes.", "en-US", true, kindTag, "Closing bracket missing", 1, "Well what yes."},
		{"never opened", "Well laugh] yes.", "en-US", true, kindTag, "Opening bracket missing", 1, "Well [laugh] yes."},
		{"stray", "Well really good] yes.", "en-US", true, kindTag, "Opening bracket missing", 1, "Well really good yes."},
		{"not a tag", "Hear [music] now.", "en-US", true, kindTag, "[music] is read aloud", 1, "Hear  now."},
		{"references", "It is so [1] and so [2, 3].", "en-US", true, kindTag, "Bracketed numbers are read aloud", 2, "It is so  and so ."},
		{"bad pause", "Wait [pause a bit] now.", "en-US", true, kindTag, "Use [pause 1s] or [pause 500ms]", 1, "Wait [pause 1s] now."},
		{"long pause", "Wait [pause 5 min] now.", "en-US", true, kindTag, "Pause must be 0.05–60 s", 1, "Wait [pause 60s] now."},
		{"stage direction", "(laughs) That is funny.", "en-US", true, kindTag, "“(laughs)” is read aloud", 1, "[laugh] That is funny."},
		{"hidden, not tidied", "zero\u200bwidth and so\u00adft.", "en-US", false, kindCharacter, "Hidden characters may cause mistakes", 2, "zerowidth and soft."},
		{"lost letters", "caf\uFFFD is open now.", "en-US", true, kindCharacter, "“\uFFFD” stands for a lost letter", 1, "caf is open now."},
		{"emoji, not tidied", "I like it ☺ and ★ too.", "en-US", false, kindCharacter, "Emoji may be read aloud", 2, "I like it  and  too."},
		{"address", "Go to https://example.com/a today.", "en-US", true, kindAwkward, "Read as “example dot com slash a”", 1, "Go to  today."},
		{"address, not tidied", "Go to www.example.com today.", "en-US", false, kindAwkward, "Address may be misread", 1, "Go to  today."},
		{"address, French", "Allez sur www.example.com maintenant.", "fr-FR", true, kindAwkward, "Address may be misread", 1, "Allez sur  maintenant."},
		{"capitals", "THIS IS LOUD but fine.", "en-US", true, kindAwkward, "Capitals don't add emphasis", 3, "this is loud but fine."},
		{"capitals, not tidied", "That is VERY loud.", "en-US", false, kindAwkward, "Capitals may be spelled out", 1, "That is very loud."},
		{"HTML, not tidied", "A <b>bold</b> word.", "en-US", false, kindAwkward, "Web code may be read aloud", 2, "A bold word."},
		{"dictionary", "The florbnic is here, the florbnic.", "en-US", true, kindPronunciation, "“florbnic” may be mispronounced", 2, ""},
		{"language", "Bonjour tout le monde, je m'appelle Marie.", "en-US", true, kindLanguage, "Text looks like French, not English (US)", 1, ""},
		{"language, English text", "I bought seven oranges at the market and it was fun.", "fr-FR", true, kindLanguage, "Text looks like English, not French", 1, ""},
		{"too long", long, "en-US", true, kindLength, "Long sentence will be split", 1, ""},
		{"no punctuation", unpunctuated, "en-US", true, kindAwkward, "Add punctuation for pauses", 1, ""},
		{"too short", "Hi.", "en-US", true, kindLength, "Short text can sound odd", 1, ""},
		{"nothing", "... --", "en-US", true, kindLength, "Nothing to read aloud", 1, ""},
	}
	for _, tt := range tests {
		var found *core.Issue
		issues := Check(tt.src, checkOptions(tt.language, tt.tidy))
		for i, is := range issues {
			if is.Kind == tt.kind && is.Message == tt.message {
				found = &issues[i]
			}
		}
		if found == nil {
			t.Errorf("%s: no such issue in %+v", tt.name, issues)
			continue
		}
		if found.Count != tt.count {
			t.Errorf("%s: count %d, want %d", tt.name, found.Count, tt.count)
		}
		if (found.Fix != "") != (tt.fixed != "") {
			t.Errorf("%s: fix %q", tt.name, found.Fix)
		} else if tt.fixed != "" {
			if got := withFixes(tt.src, *found); got != tt.fixed {
				t.Errorf("%s: fix gives %q, want %q", tt.name, got, tt.fixed)
			}
		}
	}
}

// TestAddressIsReadAsChecked compares what the check says with what is spoken.
func TestAddressIsReadAsChecked(t *testing.T) {
	for _, address := range []string{
		"https://example.com/a_b?x=1", "john_doe@mail.co.uk", "https://example.com/~me/a--b", "www.example.com/a*b",
	} {
		src := "Go to " + address + " now."
		sent := Preview(Plan(src, checkOptions("en-US", true)))
		read, _ := strings.CutPrefix(strings.TrimSuffix(sent, " now."), "Go to ")
		if issues := Check(src, checkOptions("en-US", true)); len(issues) != 1 || issues[0].Message != "Read as “"+read+"”" {
			t.Errorf("%s is read as %q, but the check says %+v", address, read, issues)
		}
	}
}

func TestCheckStaysQuiet(t *testing.T) {
	tests := []struct {
		src, language string
		tidy          bool
	}{
		{"", "en-US", true},
		{"The quick brown fox jumps over the lazy dog.", "en-US", true},
		{"Well [laugh] that [pause 1s] is a [tomato](/təˈmɑːtoʊ/).", "en-US", true},
		{"The FBI, NASA and the USA don’t agree, she said.", "en-US", true},
		{"It's $5.50 at 3:45pm on March 5th, 5 < 6.", "en-US", true},
		{"Read the [guide](https://example.com/a) and [x] this.", "en-US", true},
		{"The colour of the organisation’s unhelpful voicemail, realised twice.", "en-US", true},
		{"Je m'appelle Marie et j'habite à Paris depuis dix ans.", "fr-FR", true},
		{"I love the café in Zürich, but my iPhone is old.", "en-US", true},
		{"𝓗𝓮𝓵𝓵𝓸 𝐰𝐨𝐫𝐥𝐝, ʜᴇʟʟᴏ there my friend.", "en-US", true},
		{"NASA & FBI said the USA and the BBC are OK.", "en-US", true},
		{"The report from NASA is out, and NATO agrees.", "en-US", false},
		{"I like it ☺ and so\u00adft zero\u200bwidth ★ too.", "en-US", true}, // left out, whether anybody knows or not
	}
	for _, tt := range tests {
		if issues := Check(tt.src, checkOptions(tt.language, tt.tidy)); len(issues) > 0 {
			t.Errorf("%q: %+v", tt.src, issues)
		}
	}
}

func TestCheckVoiceMayChange(t *testing.T) {
	const message = "Voice may change between parts"
	one := "This text is short enough for one part."
	two := one + " [pause 1s] And this is the second part of it."
	for _, c := range []struct {
		name, src string
		described bool
		want      int
	}{
		{"one part", one, true, 0},
		{"two parts", two, true, 1},
		{"many parts", strings.Repeat(one+" ", 20), true, 1},
		{"no text", "", true, 0},
		{"ready-made voice", two, false, 0},
	} {
		o := checkOptions("en-US", true)
		o.FewSections = c.described
		got := 0
		for _, is := range Check(c.src, o) {
			if is.Message != message {
				continue
			}
			got += is.Count
			if !is.OfModel || is.Severity != warning || is.Fix != "" || is.Start != 0 || is.End != 0 {
				t.Errorf("%s: %+v", c.name, is)
			}
		}
		if got != c.want {
			t.Errorf("%s: %d issues, want %d", c.name, got, c.want)
		}
	}
}

func TestCheckAnyLanguage(t *testing.T) {
	o := testOptions()
	o.Language = "und"
	if issues := Check("Привет, как у тебя дела? Сегодня хорошая погода.", o); len(issues) > 0 {
		t.Errorf("got %+v", issues)
	}
}

func TestCheckPhoneticSpelling(t *testing.T) {
	o := checkOptions("en-US", true)
	o.Spec.Capabilities.Phonemes = false
	issues := Check("A [tomato](/təˈmɑːtoʊ/) and a potato.", o)
	if len(issues) != 1 || issues[0].Replace != "tomato" {
		t.Errorf("got %+v", issues)
	}
}

func TestCheckKnowsThePersonalList(t *testing.T) {
	o := checkOptions("en-US", true)
	o.Pronunciations = []core.Pronunciation{{Word: "Florbnic", Say: "florb nick"}}
	if issues := Check("The florbnic is here today.", o); len(issues) > 0 {
		t.Errorf("got %+v", issues)
	}
}

func TestCheckLimitsUnknownWords(t *testing.T) {
	var src strings.Builder
	for i := range 40 {
		src.WriteString("zq" + string(rune('a'+i%26)) + "xv" + string(rune('a'+i/26)) + " is the thing, and that is it. ")
	}
	var issues []core.Issue
	for _, is := range Check(src.String(), checkOptions("en-US", true)) {
		if is.Kind == kindPronunciation {
			issues = append(issues, is)
		}
	}
	if len(issues) != maxUnknownWords+1 || issues[len(issues)-1].Count != 40-maxUnknownWords {
		t.Errorf("got %d issues, the last is %+v", len(issues), issues[len(issues)-1])
	}
}

func TestCheckUnreadable(t *testing.T) {
	core.RegisterEngine("text-test", core.EngineType{
		New: func(context.Context, core.LoadOptions) (core.Engine, error) { return nil, nil },
		Unsupported: func(_ *core.ModelSpec, _ core.Choice, text string) []rune {
			var bad []rune
			for _, r := range text {
				if r > 0x24F && r != '—' {
					bad = append(bad, r)
				}
			}
			return bad
		},
	})
	o := checkOptions("en-US", true)
	o.Spec.Engine = "text-test"
	issues := Check("The letter ж is like ж, it is said — here.", o)
	if len(issues) != 1 || issues[0].Kind != kindCharacter || issues[0].Count != 2 || issues[0].Start != 11 || !strings.Contains(issues[0].Message, "“ж”") {
		t.Errorf("got %+v", issues)
	}
	issues = Check("The letters жщфыва and ջրայ are here with us, in the middle of this English text.", o)
	if len(issues) != 1 || issues[0].Count != 10 {
		t.Errorf("many characters: got %+v", issues)
	}
}

// TestCheckVoiceThatKnowsOnlyLetters has a voice that leaves out numbers and Latin
// letters, although another voice of the same model reads them.
func TestCheckVoiceThatKnowsOnlyLetters(t *testing.T) {
	core.RegisterEngine("text-letters", core.EngineType{
		New: func(context.Context, core.LoadOptions) (core.Engine, error) { return nil, nil },
		Unsupported: func(_ *core.ModelSpec, c core.Choice, text string) []rune {
			return slices.DeleteFunc([]rune(text), func(r rune) bool { return c.Voice != "letters" || r > 0x7F || !isWordRune(r) })
		},
	})
	o := checkOptions("uk", true)
	o.Spec.Engine = "text-letters"
	for voice, want := range map[string][]string{
		"sounds":  nil,
		"letters": {"Numbers are often misread. Write them as words. 2", "This model can't read “G” 1", "This model can't read “o” 1"},
	} {
		o.Voice = voice
		var got []string
		// The model does not see the letters of the pause and the IPA.
		for _, is := range Check("У 2024 році прийшло 15 людей, і всі вони грали в Go. [pause 1s] А потім пішли в [Go](/ɡo/).", o) {
			got = append(got, fmt.Sprint(is.Message, " ", is.Count))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q", voice, got)
		}
	}
}

func TestCheckMisreadNumbers(t *testing.T) {
	o := testOptions()
	o.Spec.Options = map[string]any{"misreadsNumbers": []any{"pl", "ar"}}
	o.Pronunciations = []core.Pronunciation{{Word: "112", Say: "sto dwanaście"}}
	for _, c := range []struct {
		language, text string
		want           []string
	}{
		{"pl", "Kupiłem 25 jabłek za 3,50 zł, czyli 10 000 groszy, dnia 2026-12-25.", []string{"25", "3,50", "10 000", "2026-12-25"}},
		{"ar", "عندي ٢٥ كتابا.", []string{"٢٥"}},
		{"pl", "Kupiłem dwadzieścia pięć jabłek na targu.", nil},
		{"pl", "Zadzwoń pod 112, a potem poczekaj [pause 2s] tutaj.", nil},
		{"de", "Ich habe 25 Äpfel auf dem Markt gekauft.", nil},
	} {
		o.Language = c.language
		var got []string
		for _, is := range Check(c.text, o) {
			if is.Message != "Numbers are often misread. Write them as words." {
				continue
			}
			units := []rune(c.text)
			got = append(got, string(units[is.Start:is.End]))
			for _, e := range is.More {
				got = append(got, string(units[e.Start:e.End]))
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s, %q: got %q, want %q", c.language, c.text, got, c.want)
		}
	}
}

// One foreign word must not make the text look foreign, nor hide that the word
// cannot be read.
func TestCheckForeignWord(t *testing.T) {
	core.RegisterEngine("text-latin", core.EngineType{
		New: func(context.Context, core.LoadOptions) (core.Engine, error) { return nil, nil },
		Unsupported: func(_ *core.ModelSpec, _ core.Choice, text string) []rune {
			return slices.DeleteFunc([]rune(text), func(r rune) bool { return r < 0x3000 })
		},
	})
	for _, src := range []string{"Hello 日本語 world.", "Bonjour tout le monde, je m'appelle Marie 日本語."} {
		o := checkOptions("en-US", true)
		o.Spec.Engine = "text-latin"
		if !slices.ContainsFunc(Check(src, o), func(is core.Issue) bool { return strings.Contains(is.Message, "can't read “日”") }) {
			t.Errorf("%s: %+v", src, Check(src, o))
		}
	}
}

func TestCheckKeptTags(t *testing.T) {
	o := checkOptions("en-US", true)
	o.KeepTags = true
	issues := Check("Well [laugh] and [chuckle] again.", o)
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "[chuckle] may be read aloud") || issues[0].Start != 17 {
		t.Errorf("got %+v", issues)
	}
}

// Swear words are ordinary words to the text check.
func TestCheckDoesNotSingleOutSwearWords(t *testing.T) {
	const src = "Well shit, what the fuck was that bullshit about, you wanker? That fuckwit is a douchebag and an asshole."
	if issues := Check(src, checkOptions("en-US", true)); len(issues) > 0 {
		t.Errorf("got %+v", issues)
	}
}

func TestCheckOrder(t *testing.T) {
	issues := Check("A florbnic [cough] and [lagh] again.", checkOptions("en-US", true))
	var kinds []string
	for _, is := range issues {
		kinds = append(kinds, is.Severity)
	}
	if got := strings.Join(kinds, " "); got != "warning warning info" || issues[0].Start > issues[1].Start {
		t.Errorf("got %s: %+v", got, issues)
	}
}

func TestWrongLanguage(t *testing.T) {
	tests := []struct{ voice, text, want string }{
		{"en-US", "Привет, как у тебя дела? Сегодня хорошая погода.", "Russian"},
		{"en-US", "你好，今天天气很好，我们去公园吧。", "Chinese"},
		{"zh-CN", "こんにちは、きょうはいい天気ですね。", "Japanese"},
		{"ja", "你好，今天天气很好，我们去公园吧，明天也去。", "Chinese"},
		{"ja", "東京は大きい都市です。", ""},
		{"ko", "안녕하세요, 오늘 날씨가 좋네요.", ""},
		{"hi", "नमस्ते, आप कैसे हैं? आज मौसम अच्छा है।", ""},
		{"ru", "The weather is nice and we are going to the park.", "English"},
		{"de", "Guten Morgen, wie geht es Ihnen heute? Ich hoffe gut.", ""},
		{"sr", "Zdravo, kako si danas? Lepo je vreme napolju.", ""},
		{"en-US", "Hola, me llamo Ana y vivo en Madrid con mi familia.", "Spanish"},
		{"en-US", "Sushi, karaoke, tsunami, origami.", ""},
		{"en-US", "Hello 日本語 world.", ""},
		{"en-US", "Hello world.", ""},
		{"en-US", strings.Repeat("supercalifragilistic", 10), ""},
		{"en-US", "Bonjour tout le monde, 日本語 je m'appelle Marie.", "French"},
		{"es", "Bom dia", ""},
		{"xx", "Hello there, how are you?", ""},
	}
	for _, tt := range tests {
		if got, _ := newLanguage(tt.voice).wrongLanguage(tt.text); got != tt.want {
			t.Errorf("%s voice, %q: got %q, want %q", tt.voice, tt.text, got, tt.want)
		}
	}
}

func TestCheckWritesTagsAsPeopleDo(t *testing.T) {
	o := checkOptions("en-US", true)
	o.Spec.Tags = []core.Tag{{ID: "clear_throat", Text: "[clear throat]"}}
	for src, want := range map[string]string{
		"Well (clears throat) yes.": "Well [clear throat] yes.",
		"Well [cler throat] yes.":   "Well [clear throat] yes.",
		"Well [clear throat yes.":   "Well [clear throat] yes.",
	} {
		issues := Check(src, o)
		if len(issues) != 1 || withFixes(src, issues[0]) != want {
			t.Errorf("%q: got %+v, want %q", src, issues, want)
		}
	}
}

func TestStandInsMustWork(t *testing.T) {
	spec := &core.ModelSpec{Tags: []core.Tag{{ID: "chuckle"}, {ID: "laugh", Tested: true}, {ID: "sniff"}}}
	if tag, exact := modelTag(spec, "giggle"); tag == nil || tag.ID != "laugh" || exact {
		t.Errorf("for a giggle: %+v", tag)
	}
	if tag, _ := modelTag(spec, "sniffle"); tag != nil {
		t.Errorf("for a sniffle: %+v", tag)
	}
	if tag, exact := modelTag(spec, "sniff"); tag == nil || !exact {
		t.Error("a tag that somebody typed is sent, whether it works or not")
	}
}
