package text

import (
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/abadojack/whatlanggo"
)

// detectable are the languages the detector is allowed to answer, by base
// code. Fewer choices means fewer wrong guesses on short text.
var detectable = map[string]struct {
	name string
	lang whatlanggo.Lang
}{
	"en": {"English", whatlanggo.Eng}, "de": {"German", whatlanggo.Deu}, "fr": {"French", whatlanggo.Fra},
	"es": {"Spanish", whatlanggo.Spa}, "it": {"Italian", whatlanggo.Ita}, "pt": {"Portuguese", whatlanggo.Por},
	"nl": {"Dutch", whatlanggo.Nld}, "pl": {"Polish", whatlanggo.Pol}, "sv": {"Swedish", whatlanggo.Swe},
	"da": {"Danish", whatlanggo.Dan}, "no": {"Norwegian", whatlanggo.Nob}, "fi": {"Finnish", whatlanggo.Fin},
	"cs": {"Czech", whatlanggo.Ces}, "tr": {"Turkish", whatlanggo.Tur}, "vi": {"Vietnamese", whatlanggo.Vie},
	"hu": {"Hungarian", whatlanggo.Hun}, "ro": {"Romanian", whatlanggo.Ron}, "hr": {"Croatian", whatlanggo.Hrv},
	"sl": {"Slovenian", whatlanggo.Slv}, "et": {"Estonian", whatlanggo.Est}, "lv": {"Latvian", whatlanggo.Lav},
	"lt": {"Lithuanian", whatlanggo.Lit}, "id": {"Indonesian", whatlanggo.Ind},
	"ru": {"Russian", whatlanggo.Rus}, "uk": {"Ukrainian", whatlanggo.Ukr}, "bg": {"Bulgarian", whatlanggo.Bul},
	"sr": {"Serbian", whatlanggo.Srp},
	"ar": {"Arabic", whatlanggo.Arb}, "fa": {"Persian", whatlanggo.Pes}, "ur": {"Urdu", whatlanggo.Urd},
	"hi": {"Hindi", whatlanggo.Hin}, "ne": {"Nepali", whatlanggo.Nep}, "mr": {"Marathi", whatlanggo.Mar},
}

// lookAlikes groups languages that are easy to mix up. Text needs to be longer
// before one is told from another.
var lookAlikes = []string{"no da sv is", "cs sk", "es pt ca gl it", "ru uk bg sr", "hr sr sl bs", "id ms jv", "hi ne mr", "ar fa ur"}

var baseOf = sync.OnceValue(func() map[whatlanggo.Lang]string {
	bases := map[whatlanggo.Lang]string{}
	for base, d := range detectable {
		bases[d.lang] = base
	}
	return bases
})

var whitelist = sync.OnceValue(func() map[whatlanggo.Lang]bool {
	allowed := map[whatlanggo.Lang]bool{}
	for lang := range baseOf() {
		allowed[lang] = true
	}
	return allowed
})

// Words that nearly every English sentence has and other languages do not.
var englishMarkers = wordSet(`the and of is was that it with for you are this have not but they his her she from what
	which would there their been were has had will your can who when out about all my be to an at by we i'm it's don't`)

const (
	clearlyEnglish = 0.25 // share of words that are englishMarkers
	clearlyNot     = 0.02
	mostlyListed   = 0.9 // share of words in the English dictionary
	minEnglish     = 25  // letters
)

// englishShare returns which part of the words are typical for English, and
// which part are in the English word list.
func englishShare(sample string) (markers, listed float64) {
	words := 0.0
	for _, w := range strings.Fields(sample) {
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) })
		if w == "" {
			continue
		}
		w = strings.ReplaceAll(strings.ToLower(w), "’", "'")
		words++
		if englishMarkers[w] {
			markers++
		}
		if isEnglishWord(w) {
			listed++
		}
	}
	if words == 0 {
		return 0, 0
	}
	return markers / words, listed / words
}

const (
	// With these figures, 0.25% of 17000 short texts (30 letters or more) from
	// Tatoeba, in 30 languages, were taken for another one; no English one was.
	minConfidence  = 0.9
	minLetters     = 40
	minLookAlike   = 200
	letterSample   = 400 // enough letters for the detector
	minOtherScript = 8
	minWords       = 4 // a few names or one invented word prove nothing
)

// script is a writing system and the languages that use it here.
type script struct {
	name  string // for messages
	table *unicode.RangeTable
	bases map[string]bool
}

var scripts = []script{
	{"Chinese", unicode.Han, wordSet("zh ja")},
	{"Japanese", unicode.Hiragana, wordSet("ja")},
	{"Japanese", unicode.Katakana, wordSet("ja")},
	{"Korean", unicode.Hangul, wordSet("ko")},
	{"Cyrillic", unicode.Cyrillic, wordSet("ru uk bg sr kk ky be mk mn")},
	{"Arabic", unicode.Arabic, wordSet("ar fa ur ps")},
	{"Devanagari", unicode.Devanagari, wordSet("hi ne mr sa")},
	{"Greek", unicode.Greek, wordSet("el")},
	{"Hebrew", unicode.Hebrew, wordSet("he yi")},
	{"Thai", unicode.Thai, wordSet("th")},
	{"Georgian", unicode.Georgian, wordSet("ka")},
	{"Armenian", unicode.Armenian, wordSet("hy")},
	{"Bengali", unicode.Bengali, wordSet("bn as")},
	{"Tamil", unicode.Tamil, wordSet("ta")},
	{"Telugu", unicode.Telugu, wordSet("te")},
	{"Malayalam", unicode.Malayalam, wordSet("ml")},
	{"Kannada", unicode.Kannada, wordSet("kn")},
	{"Gujarati", unicode.Gujarati, wordSet("gu")},
}

const latin = -1 // index for Latin letters and scripts that are not listed

func scriptOf(r rune) int {
	if r < 0x370 {
		return latin
	}
	for i := range scripts {
		if unicode.Is(scripts[i].table, r) {
			return i
		}
	}
	return latin
}

// wrongLanguage returns what the text seems to be written in when that is
// clearly not l, or "". sameLetters is false when the writing system gave it away.
func (l language) wrongLanguage(sample string) (name string, sameLetters bool) {
	counts := map[int]int{}
	total := 0
	for _, r := range sample {
		if unicode.IsLetter(r) {
			counts[scriptOf(r)]++
			total++
		}
	}
	if name := l.wrongScript(counts, total); name != "" {
		return l.refine(name, sample), false
	}
	return l.wrongWords(mainWords(sample, counts)), true
}

// mainWords leaves out the words with letters of another writing system than
// most of the text, such as one Japanese word in an English sentence.
func mainWords(sample string, counts map[int]int) []string {
	most := latin
	for script, n := range counts {
		if n > counts[most] {
			most = script
		}
	}
	return slices.DeleteFunc(strings.Fields(sample), func(w string) bool {
		return strings.ContainsFunc(w, func(r rune) bool { return unicode.IsLetter(r) && scriptOf(r) != most })
	})
}

// wrongWords is wrongLanguage for languages that use the same letters.
func (l language) wrongWords(words []string) string {
	sample := strings.Join(words, " ")
	total := 0
	for _, r := range sample {
		if unicode.IsLetter(r) {
			total++
		}
	}
	markers, listed := englishShare(sample)
	if !l.english() && markers >= clearlyEnglish && total >= minEnglish {
		return detectable["en"].name
	}
	if l.english() && (markers >= clearlyEnglish || listed >= mostlyListed) {
		return ""
	}
	need := minConfidence
	switch {
	case total < minEnglish || len(words) < minWords:
		return ""
	case l.english() && markers <= clearlyNot: // two signs agree, so each may be weaker
		need = minConfidence / 3
	case total < minLetters:
		return ""
	}
	base := detectBase(sample, need)
	if base == "" || base == l.base || detectable[l.base].name == "" {
		return ""
	}
	if total < minLookAlike && lookAlike(base, l.base) {
		return ""
	}
	return detectable[base].name
}

// wrongScript names the main writing system of the text when l does not use it.
func (l language) wrongScript(counts map[int]int, total int) string {
	usesLatin := true
	for _, s := range scripts {
		if s.bases[l.base] {
			usesLatin = false
		}
	}
	kana := counts[1] + counts[2]
	if kana >= minOtherScript && l.base == "zh" {
		return "Japanese"
	}
	if l.base == "ja" && kana == 0 && counts[0] >= 2*minOtherScript {
		return "Chinese"
	}
	for i, n := range counts {
		switch {
		case n < minOtherScript || 2*n <= total:
		case i == latin && !usesLatin && l.base != "sr":
			return "Latin"
		case i != latin && !scripts[i].bases[l.base]:
			if kana > 0 && i == 0 {
				return "Japanese"
			}
			return scripts[i].name
		}
	}
	return ""
}

// refine turns the name of a script into a language when it is shared.
func (l language) refine(scriptName, sample string) string {
	switch scriptName {
	case "Latin", "Cyrillic", "Arabic", "Devanagari":
	default:
		return scriptName
	}
	if base := detectBase(sample, minConfidence/6); base != "" && base != l.base {
		return detectable[base].name
	}
	if scriptName == "Latin" {
		return "a language with Latin letters"
	}
	return "a language with " + scriptName + " letters"
}

// detectBase guesses the language of the text, or returns "" when unsure.
func detectBase(sample string, confidence float64) string {
	info := whatlanggo.DetectWithOptions(sample, whatlanggo.Options{Whitelist: whitelist()})
	if info.Confidence < confidence {
		return ""
	}
	return baseOf()[info.Lang]
}

func lookAlike(a, b string) bool {
	for _, group := range lookAlikes {
		set := " " + group + " "
		if strings.Contains(set, " "+a+" ") && strings.Contains(set, " "+b+" ") {
			return true
		}
	}
	return false
}
