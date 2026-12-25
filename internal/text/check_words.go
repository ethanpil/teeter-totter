package text

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const (
	// maxUnknownWords is how many different words are listed before the rest are
	// only counted. Names are common, so a long list would be noise.
	maxUnknownWords = 8
	// maxLookUps bounds the time spent on text full of unknown words.
	maxLookUps = 1000
	// longestWord is more than any English word; longer ones are codes.
	longestWord = 30
)

// words looks at addresses, capitals and, for English, words that the
// pronunciation dictionary does not have.
func (c *checker) words(english bool) {
	w := wordChecker{checker: c, english: english, known: map[string]bool{}, unknown: map[string]bool{}}
	for _, it := range c.items {
		if it.Kind == KindText {
			w.text(it.from, it.to)
		}
	}
}

type wordChecker struct {
	*checker
	english bool
	known   map[string]bool // words looked up before
	unknown map[string]bool // words already listed
	misses  int             // words that were not found
	shout   int             // capitals before this position are shouted
}

func (w *wordChecker) text(from, to int) {
	for i := from; i < to; {
		if past := w.afterReported(i); past > i { // [lagh] was dealt with as a tag
			i = past
			continue
		}
		if c := w.src[i]; c <= ' ' {
			i++
			continue
		}
		end := i
		for end < to && w.src[end] > ' ' {
			end++
		}
		w.chunk(i, end)
		i = end
	}
}

// afterReported returns the end of the bracketed word at i that already has an
// issue, or i.
func (w *wordChecker) afterReported(i int) int {
	for len(w.bracketed) > 0 && w.bracketed[0].to <= i {
		w.bracketed = w.bracketed[1:]
	}
	if len(w.bracketed) > 0 && w.bracketed[0].from <= i {
		return w.bracketed[0].to
	}
	return i
}

// chunk checks what stands between two spaces.
func (w *wordChecker) chunk(from, to int) {
	s := w.src[from:to]
	if strings.ContainsAny(s, "@./") && w.address(from, to) {
		return
	}
	plain := !strings.ContainsAny(s, "_/\\@#0123456789")
	for i := from; i < to; {
		end := wordEnd(w.src[:to], i)
		if end == i {
			_, n := utf8.DecodeRuneInString(w.src[i:])
			i += n
			continue
		}
		word := w.src[i:end]
		switch {
		case isCapitals(word):
			w.capitals(i, end, word)
		case w.english && plain:
			w.lookUp(i, end, word)
		}
		i = end
	}
}

func (w *wordChecker) address(from, to int) bool {
	from += len(w.src[from:to]) - len(strings.TrimLeft(w.src[from:to], `("'<[{`))
	raw := strings.TrimRight(w.src[from:to], `.,;:!?'")]}>…`)
	kind := addressKindOf(raw)
	if kind == notAddress {
		return false
	}
	if kind == fileName {
		return true
	}
	is := core.Issue{Kind: kindAwkward, Severity: info, Fix: "Remove it"}
	if w.o.Tidy && w.lang.english() {
		is.Message = fmt.Sprintf("This address is read as “%s”.", clip(speakAddress(raw), 60))
	} else {
		is.Severity = warning
		is.Message = "Addresses are read letter by letter or as odd words. Say it in your own words instead."
	}
	w.add("address:"+raw, from, from+len(raw), is)
	return true
}

func isCapitals(s string) bool {
	if len(s) < 2 || s[0] >= 'a' && s[0] <= 'z' {
		return false
	}
	letters := 0
	for _, r := range s {
		if unicode.IsLower(r) || isWide(r) {
			return false
		}
		if unicode.IsUpper(r) {
			letters++
		}
	}
	return letters >= 2
}

// letterNames are short forms that are said as a word and always written in
// capitals.
var letterNames = wordSet(`NASA NATO UNESCO UNICEF OPEC AIDS NAFTA FIFA UEFA ASEAN DARPA NOAA FEMA OSHA ASAP SWAT IEEE
	IKEA LEGO NASCAR NASDAQ COVID SCUBA`)

func (w *wordChecker) capitals(from, to int, word string) {
	if from >= w.shout {
		if stop, words := shoutedRun(w.src, from); words >= 3 || words == 2 && len(word) > 3 {
			w.shout = stop
		}
	}
	shouted := from < w.shout
	if !shouted && w.o.Tidy {
		return
	}
	if letterNames[word] || w.english && !readAsWord(word, shouted) || !w.english && (!shouted || utf8.RuneCountInString(word) < 4) {
		return
	}
	is := core.Issue{Kind: kindAwkward, Severity: warning, Fix: "Use small letters", Replace: strings.ToLower(word),
		Message: "Words in capitals may be spelled out letter by letter, and do not sound louder."}
	if w.english && w.o.Tidy {
		is.Severity, is.Message = info, "Words in capitals are read like any other word, not louder."
	}
	if strings.HasPrefix(is.Replace, "i'") {
		is.Replace = "I" + is.Replace[1:]
	}
	w.add("capitals", from, to, is)
}

func (w *wordChecker) lookUp(from, to int, word string) {
	if len(word) < 3 || len(word) > longestWord || w.misses >= maxLookUps || w.isKnown(word) {
		return
	}
	w.misses++
	is := core.Issue{Kind: kindPronunciation, Severity: info,
		Message: fmt.Sprintf("“%s” is not in the dictionary, so the voice will guess. Listen to it, and teach the pronunciation if it sounds wrong.", word)}
	key := "word:" + strings.ToLower(word)
	if !w.unknown[key] {
		if len(w.unknown) == maxUnknownWords {
			is.Message = "More words are not in the dictionary."
			key = "words"
		} else {
			w.unknown[key] = true
		}
	}
	w.add(key, from, to, is)
}

func (w *wordChecker) isKnown(word string) bool {
	known, seen := w.known[word]
	if !seen {
		entry, _ := w.personal.match(word, firstRune(word))
		known = entry != nil || hasInnerCapital(word) || isKnownForm(strings.ToLower(word)) || !isLatinWord(word)
		w.known[word] = known
	}
	return known
}

// hasInnerCapital spots brand names such as "iPhone", which people coin freely.
func hasInnerCapital(word string) bool {
	return strings.IndexFunc(word[1:], unicode.IsUpper) >= 0
}

func isLatinWord(word string) bool {
	return strings.IndexFunc(word, func(r rune) bool { return r >= 0x250 && !unicode.IsMark(r) && r != '’' }) < 0
}

var wordEndings = []struct{ cut, add string }{
	{"s", ""}, {"es", ""}, {"ies", "y"}, {"ed", ""}, {"ed", "e"}, {"d", ""}, {"ing", ""}, {"ing", "e"}, {"ly", ""},
	{"er", ""}, {"est", ""}, {"ness", ""}, {"less", ""}, {"ish", ""}, {"able", ""}, {"'ll", ""}, {"'d", ""}, {"'ve", ""},
	{"'re", ""}, {"s'", "s"},
}

var wordBeginnings = []string{"un", "re", "non", "over", "super", "anti", "pre", "mis", "multi"}

// isKnownForm accepts words of the list with a common ending or beginning, and
// two listed words written as one.
func isKnownForm(word string) bool {
	word = strings.ReplaceAll(word, "’", "'")
	if isEnglishWord(word) {
		return true
	}
	for _, e := range wordEndings {
		if stem, ok := strings.CutSuffix(word, e.cut); ok && len(stem) >= 3 && isEnglishWord(stem+e.add) {
			return true
		}
	}
	for _, b := range wordBeginnings {
		if stem, ok := strings.CutPrefix(word, b); ok && len(stem) >= 4 && isEnglishWord(stem) {
			return true
		}
	}
	for i := 4; i <= len(word)-4; i++ { // "voicemail"
		if utf8.RuneStart(word[i]) && isEnglishWord(word[:i]) && isEnglishWord(word[i:]) {
			return true
		}
	}
	return false
}
