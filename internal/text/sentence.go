package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Fillers stand in for markup while looking for sentence ends. They keep every
// byte position the same.
const (
	tagFiller  = '\x01' // counts as a space, but its line is not empty
	wordFiller = 'a'
)

// shadow is src with markup replaced by fillers, so that brackets and phonetic
// letters are not mistaken for punctuation.
func shadow(src string, items []Item) string {
	var b []byte
	for _, it := range items {
		if it.Kind == KindText {
			continue
		}
		if b == nil {
			b = []byte(src)
		}
		fill := byte(tagFiller)
		if it.Kind == KindPhonetic {
			fill = wordFiller
			if unicode.IsUpper(firstRune(it.Word)) {
				fill = 'A'
			}
		}
		for i := it.from; i < it.to; i++ {
			b[i] = fill
		}
	}
	if b == nil {
		return src
	}
	return string(b)
}

func isBlank(r rune) bool { return r == tagFiller || unicode.IsSpace(r) }

// sentenceEnd returns where the first sentence of s ends, closing quotes
// included. s is one line, or several that belong together.
func (l language) sentenceEnd(s string) int {
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf && c != '.' && c != '!' && c != '?' {
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if !endsSentence(r) {
			i += n
			continue
		}
		mark := i
		var wide bool
		for ; endsSentence(r); r, n = utf8.DecodeRuneInString(s[i:]) {
			wide = wide || endsWithoutSpace(r)
			i += n
		}
		stop := i
		for isCloser(r) {
			i += n
			r, n = utf8.DecodeRuneInString(s[i:])
		}
		if i == len(s) || l.isEnd(s, mark, stop, i, wide) {
			return i
		}
	}
	return len(s)
}

// isEnd decides whether the marks s[mark:stop], with closing quotes up to end,
// finish a sentence.
func (l language) isEnd(s string, mark, stop, end int, wide bool) bool {
	next := firstRune(s[end:])
	if wide {
		// 「行く。」と言った goes on after the quote.
		return stop == end || isBlank(next) || isOpener(next) || !unicode.IsLetter(next)
	}
	if !isBlank(next) {
		return isWide(next) && s[mark] != '.'
	}
	following := strings.TrimLeftFunc(s[end:], func(r rune) bool { return isBlank(r) || isOpener(r) })
	if unicode.IsLower(firstRune(following)) {
		return false
	}
	if s[mark:stop] != "." {
		return true
	}
	return !l.isAbbreviation(s[:mark], following)
}

// isAbbreviation reports whether a full stop after before belongs to a
// shortened word rather than to the sentence.
func (l language) isAbbreviation(before, following string) bool {
	from := strings.LastIndexFunc(before, func(r rune) bool { return isBlank(r) || isOpener(r) }) + 1
	if from > 0 {
		_, n := utf8.DecodeRuneInString(before[from-1:])
		from += n - 1
	}
	word := before[from:]
	if word == "" {
		return false
	}
	nextDigit := unicode.IsDigit(firstRune(following))
	if isNumeral(word) {
		listNumber := strings.TrimSpace(before[:from]) == ""
		return listNumber || l.ordinalDot() && len(word) <= 2
	}
	lower := strings.ToLower(word)
	if dot := strings.LastIndexByte(word, '.'); dot >= 0 { // e.g, U.S, z.B
		last := word[dot+1:]
		if utf8.RuneCountInString(last) > 1 && !neverEnds[l.base][lower] {
			return false
		}
		return lower != "a.m" && lower != "p.m" && !startsSentence(following)
	}
	if utf8.RuneCountInString(word) == 1 && unicode.IsLetter(firstRune(word)) {
		return !startsSentence(following) && !(word == "I" && l.english())
	}
	return neverEnds[l.base][lower] || nextDigit && beforeNumber[lower]
}

func isNumeral(s string) bool {
	return s != "" && strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }) < 0
}

// ordinalDot reports languages that write "5." for "fifth".
func (l language) ordinalDot() bool {
	switch l.base {
	case "de", "da", "no", "is", "fi", "et", "cs", "sk", "sl", "hr", "sr", "hu", "lv", "pl", "tr", "lb":
		return true
	}
	return false
}

// startsSentence reports whether s begins with a word that often opens an
// English sentence, so "Plan B. Then" is two sentences and "J. Smith" is not.
func startsSentence(s string) bool {
	end := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' && r != '’' })
	if end < 0 {
		end = len(s)
	}
	word, _, _ := strings.Cut(strings.ReplaceAll(s[:end], "’", "'"), "'")
	return sentenceOpeners[word]
}

func wordSet(words string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(words) {
		set[w] = true
	}
	return set
}

var sentenceOpeners = wordSet(`The Then This That There These Those It He She We They You I My Our Your His Her Their
	But And So Or If In On At As For From To With Without After Before When Where While What Why How Who Which
	A An Is Are Was Were Do Does Did Can Could Will Would Should Not No Yes Now Here Also However Please Let One
	Some All Many Most Each Every Another Both By Of`)

// neverEnds holds shortened words that are followed by a name or number, per
// language. Shortened words that can close a sentence, such as "etc.", are not
// here: the capital letter after them decides.
var neverEnds = map[string]map[string]bool{
	"en": wordSet(`mr mrs ms mx dr prof rev hon gen col lt capt cpt sgt maj cpl cmdr adm sen rep gov pres st mt ft
		messrs mme mlle fr sr sra supt insp vs v e.g i.e cf approx`),
	"de": wordSet(`hr fr frl dr prof st nr str bzw ca vgl evtl ggf z.b d.h u.a z.t inkl exkl max min abs art bd dipl ing`),
	"fr": wordSet(`m mm mme mmes mlle dr pr st ste cf av env p.ex vol art`),
	"es": wordSet(`sr sra srta sres dr dra d dña ud uds prof lic ing gral avda núm pág art vol ee p.ej aprox`),
	"it": wordSet(`sig sigg dott prof ing avv pag art vol ca es`),
	"pt": wordSet(`sr sra srta dr dra prof eng av pág art vol p.ex aprox`),
	"nl": wordSet(`dhr mevr mr dr drs ir ing prof bijv nr blz ca d.w.z o.a t.o.v`),
	"pl": wordSet(`dr prof inż mgr ul al św np tzw m.in ok im`),
	"ru": wordSet(`г ул пр им проф др руб тыс стр рис см т.е т.к`),
	"uk": wordSet(`м вул просп ім проф див т.зв рис стор`),
	"sv": wordSet(`dr prof t.ex bl.a ca nr`),
	"da": wordSet(`dr prof f.eks bl.a ca nr hr fr`),
	"no": wordSet(`dr prof f.eks bl.a ca nr hr fr`),
	"cs": wordSet(`p pí dr prof ing mgr např tzv č ul sv`),
	"tr": wordSet(`dr prof doç av sn örn bkz no cad sok`),
}

var beforeNumber = wordSet(`no nos nr vol vols fig figs p pp ch sec art eq ref ext tel jan feb mar apr jun jul aug sep
	sept oct nov dec mon tue tues wed thu thur thurs fri approx est ca c n núm pág pag blz str s č`)
