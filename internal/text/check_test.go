package text

import (
	"context"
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
		{"unsupported tag", "Well [cough] yes [cough] no.", "en-US", true, kindTag, "has no “cough” sound, so it is left out", 2, "Well  yes  no."},
		{"stand-in", "Well [chuckle] yes.", "en-US", true, kindTag, "it uses “laugh” instead", 1, ""},
		{"misspelled", "Well [lagh] yes.", "en-US", true, kindTag, "Did you mean [laugh]?", 1, "Well [laugh] yes."},
		{"never closed", "Well [laugh yes.", "en-US", true, kindTag, "has no closing bracket", 1, "Well [laugh] yes."},
		{"never closed, not a tag", "Well [what yes.", "en-US", true, kindTag, "never closed", 1, "Well what yes."},
		{"never opened", "Well laugh] yes.", "en-US", true, kindTag, "has no opening bracket", 1, "Well [laugh] yes."},
		{"stray", "Well really good] yes.", "en-US", true, kindTag, "never opened", 1, "Well really good yes."},
		{"not a tag", "Hear [music] now.", "en-US", true, kindTag, "“[music]” is not a tag, so it is read aloud", 1, "Hear  now."},
		{"references", "It is so [1] and so [2, 3].", "en-US", true, kindTag, "Numbers in brackets, such as [1]", 2, "It is so  and so ."},
		{"bad pause", "Wait [pause a bit] now.", "en-US", true, kindTag, "Write a pause like this", 1, "Wait [pause 1s] now."},
		{"long pause", "Wait [pause 5 min] now.", "en-US", true, kindTag, "0.05 to 60 seconds", 1, "Wait [pause 60s] now."},
		{"stage direction", "(laughs) That is funny.", "en-US", true, kindTag, "write [laugh]", 1, "[laugh] That is funny."},
		{"hidden", "zero\u200bwidth and so\u00adft.", "en-US", true, kindCharacter, "Hidden characters", 2, "zerowidth and soft."},
		{"lost letters", "caf\uFFFD is open now.", "en-US", true, kindCharacter, "lost", 1, "caf is open now."},
		{"emoji", "I like it ☺ and ★ too.", "en-US", true, kindCharacter, "Emoji are left out", 2, "I like it  and  too."},
		{"emoji, not tidied", "I like it ☺ very much.", "en-US", false, kindCharacter, "Emoji may be", 1, "I like it  very much."},
		{"address", "Go to https://example.com/a today.", "en-US", true, kindAwkward, "read as “example dot com slash a”", 1, "Go to  today."},
		{"address, not tidied", "Go to www.example.com today.", "en-US", false, kindAwkward, "letter by letter", 1, "Go to  today."},
		{"address, French", "Allez sur www.example.com maintenant.", "fr-FR", true, kindAwkward, "letter by letter", 1, "Allez sur  maintenant."},
		{"capitals", "THIS IS LOUD but fine.", "en-US", true, kindAwkward, "read like any other word", 3, "this is loud but fine."},
		{"capitals, not tidied", "That is VERY loud.", "en-US", false, kindAwkward, "spelled out", 1, "That is very loud."},
		{"HTML, not tidied", "A <b>bold</b> word.", "en-US", false, kindAwkward, "code from a web page", 2, "A bold word."},
		{"dictionary", "The florbnic is here, the florbnic.", "en-US", true, kindPronunciation, "“florbnic” is not in the dictionary", 2, ""},
		{"language", "Bonjour tout le monde, je m'appelle Marie.", "en-US", true, kindLanguage, "looks like French, but the voice speaks English (US)", 1, ""},
		{"language, English text", "I bought seven oranges at the market and it was fun.", "fr-FR", true, kindLanguage, "looks like English, but the voice speaks French", 1, ""},
		{"too long", long, "en-US", true, kindLength, "too long for Test model", 1, ""},
		{"no punctuation", unpunctuated, "en-US", true, kindAwkward, "no punctuation", 1, ""},
		{"too short", "Hi.", "en-US", true, kindLength, "Very short", 1, ""},
		{"nothing", "... --", "en-US", true, kindLength, "nothing to read aloud", 1, ""},
	}
	for _, tt := range tests {
		var found *core.Issue
		issues := Check(tt.src, checkOptions(tt.language, tt.tidy))
		for i, is := range issues {
			if is.Kind == tt.kind && strings.Contains(is.Message, tt.message) {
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
		if issues := Check(src, checkOptions("en-US", true)); len(issues) != 1 || issues[0].Message != "This address is read as “"+read+"”." {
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
	}
	for _, tt := range tests {
		if issues := Check(tt.src, checkOptions(tt.language, tt.tidy)); len(issues) > 0 {
			t.Errorf("%q: %+v", tt.src, issues)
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
		Unsupported: func(_ *core.ModelSpec, _, text string) []rune {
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

// One foreign word must not make the text look foreign, nor hide that the word
// cannot be read.
func TestCheckForeignWord(t *testing.T) {
	core.RegisterEngine("text-latin", core.EngineType{
		New: func(context.Context, core.LoadOptions) (core.Engine, error) { return nil, nil },
		Unsupported: func(_ *core.ModelSpec, _, text string) []rune {
			return slices.DeleteFunc([]rune(text), func(r rune) bool { return r < 0x3000 })
		},
	})
	for _, src := range []string{"Hello 日本語 world.", "Bonjour tout le monde, je m'appelle Marie 日本語."} {
		o := checkOptions("en-US", true)
		o.Spec.Engine = "text-latin"
		if !slices.ContainsFunc(Check(src, o), func(is core.Issue) bool { return strings.Contains(is.Message, "cannot read “日”") }) {
			t.Errorf("%s: %+v", src, Check(src, o))
		}
	}
}

func TestCheckKeptTags(t *testing.T) {
	o := checkOptions("en-US", true)
	o.KeepTags = true
	issues := Check("Well [laugh] and [chuckle] again.", o)
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "read the tag aloud") || issues[0].Start != 17 {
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
