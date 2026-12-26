// Package numbers writes numbers as words in French, German, Spanish, Italian,
// Portuguese and Dutch, for models that cannot read digits: amounts, money,
// percentages, ordinals, dates, times and measures. Signs such as & and + become
// words too. Everything else stays as it is.
//
// It follows common usage and looks at the words around a number to guess its
// grammar. English has its own rules in internal/text.
package numbers

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var grammars = map[string]*grammar{
	"fr": french, "de": german, "es": spanish, "it": italian, "pt": portuguese, "pt-pt": europeanPortuguese, "nl": dutch,
}

func grammarOf(language string) *grammar {
	language = strings.ToLower(language)
	if g := grammars[language]; g != nil {
		return g
	}
	base, _, _ := strings.Cut(language, "-")
	return grammars[base]
}

// Spell writes the numbers and signs of a text as words. language is a BCP 47
// code. Text in a language without rules comes back unchanged.
func Spell(text, language string) string {
	g := grammarOf(language)
	if g == nil {
		return text
	}
	t := speller{g: g, s: plain.Replace(text)}
	t.b.Grow(len(text) + len(text)/4)
	for t.i < len(t.s) {
		if !t.step() {
			_, n := utf8.DecodeRuneInString(t.s[t.i:])
			t.copy(t.i + n)
		}
	}
	return t.b.String()
}

// plain replaces variants that mean the same, so that the rules need to know
// only one form.
var plain = strings.NewReplacer(" ½", " 1/2", "½", " 1/2", " ¼", " 1/4", "¼", " 1/4", " ¾", " 3/4", "¾", " 3/4", "⅓", " 1/3", "⅔", " 2/3",
	"℃", "°C", "℉", "°F", "\u00a0", " ", "\u202f", " ", "\u2009", " ")

// speller walks through the text once. At each place the first rule that fits
// writes its words.
type speller struct {
	g      *grammar
	s      string
	i      int // next byte to read
	b      strings.Builder
	last   rune // last character written
	spoken int  // where the last number that was read ended, or 0

	// What was read last, for the rules that look back. Each holds only while its
	// end is where the text goes on.
	read     amount // a bare number
	measured int    // end of a measure or price
	until    int    // start of the second time in "14.00 bis 18.00"
	labelled int    // end of "Nr." or the like, where the next number counts nothing
	ordered  int    // end of an ordinal or date
	article  string // the word in front of it
}

// say writes words in place of what is read, kept apart from their neighbours.
func (t *speller) say(words string, end int) {
	first, _ := utf8.DecodeRuneInString(words)
	if isWord(t.last) && isWord(first) {
		t.b.WriteByte(' ')
	}
	t.b.WriteString(words)
	t.last, _ = utf8.DecodeLastRuneInString(words)
	t.i, t.spoken = end, end
}

// copy writes the source up to end unchanged.
func (t *speller) copy(end int) {
	first, _ := utf8.DecodeRuneInString(t.s[t.i:])
	if t.spoken == t.i && isWord(t.last) && isWord(first) {
		t.b.WriteByte(' ')
	}
	t.b.WriteString(t.s[t.i:end])
	t.last, _ = utf8.DecodeLastRuneInString(t.s[t.i:end])
	t.i = end
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func startsUpper(word string) bool {
	r, _ := utf8.DecodeRuneInString(word)
	return unicode.IsUpper(r)
}

func (t *speller) at(j int) byte {
	if j < 0 || j >= len(t.s) {
		return 0
	}
	return t.s[j]
}

// from returns the rest of the text at j.
func (t *speller) from(j int) string { return t.s[min(j, len(t.s)):] }

// ends reports whether a word or number ends at j.
func (t *speller) ends(j int) bool {
	r, _ := utf8.DecodeRuneInString(t.from(j))
	return !isWord(r)
}

// wordBefore returns the word in front of the reading position. An elided word
// such as "l'" counts.
func (t *speller) wordBefore() string { return t.wordBeforeAny(" '’") }

// wordBeforeAny finds the word before the given marks.
func (t *speller) wordBeforeAny(marks string) string {
	s := strings.TrimRight(t.s[:t.i], marks)
	return s[strings.LastIndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })+1:]
}

// wordAfter returns the word that follows a space at j, or "".
func (t *speller) wordAfter(j int) string {
	if t.at(j) != ' ' {
		return ""
	}
	s := t.s[j+1:]
	if end := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }); end >= 0 {
		s = s[:end]
	}
	return s
}

var elided = regexp.MustCompile(`^['’]\pL`)

// longest finds the longest key of a table that s starts with. A key that ends
// with a letter must not go on as a longer word, nor be one itself, as in "s'est".
func longest[T any](table map[string]T, s string) (key string) {
	for k := range table {
		if len(k) <= len(key) || !strings.HasPrefix(s, k) {
			continue
		}
		last, _ := utf8.DecodeLastRuneInString(k)
		next, _ := utf8.DecodeRuneInString(s[len(k):])
		if !unicode.IsLetter(last) || !isWord(next) && !elided.MatchString(s[len(k):]) || last == 'º' && unicode.IsDigit(next) { // nº5
			key = k
		}
	}
	return key
}

func (t *speller) step() bool {
	c := t.s[t.i]
	switch {
	case isDigit(c):
		return t.phone() || t.fullDate() || t.isoDate() || t.codeNumber() || t.dayAndMonth() || t.shortDate() ||
			t.time() || t.hours() || t.fraction() || t.number()
	case c == '-' || strings.HasPrefix(t.s[t.i:], "–") || strings.HasPrefix(t.s[t.i:], minusSign):
		return t.dash()
	case c == '+' && t.phone():
		return true
	case c == '/':
		return t.slash()
	case c == ' ' && t.betweenNumbers():
		return true
	}
	return t.money() || t.shortForm() || t.sign()
}

// ---- signs -----------------------------------------------------------------

// minusSign is no hyphen: between numbers it never means a range or a score.
const minusSign = "−"

// dash reads "-5" as minus and "10-20" as "10 to 20".
func (t *speller) dash() bool {
	end := t.i + 1
	if t.s[t.i] != '-' {
		end = t.i + len("–")
	}
	before, isMinus := t.at(t.i-1), t.s[t.i:end] == minusSign
	switch {
	case isMinus && !isDigit(t.at(end)): // models know only the hyphen
		t.b.WriteByte('-')
		t.i, t.last = end, '-'
		return true
	case !isDigit(t.at(end)):
		return false
	case t.spoken == t.i && t.i > 0 && before != '^':
		t.say(t.dashWord(end), end)
		return true
	case t.i == 0 || strings.IndexByte(" (\n^", before) >= 0:
		t.say(t.g.minus+" ", end)
		return true
	case isMinus: // k−1
		t.say(" "+t.g.minus+" ", end)
		return true
	}
	return false
}

// highestScore is the limit for reading "3-0" as the result of a match.
const highestScore = 30

// dashWord tells what a dash between numbers means: "10-20" is a range, but
// numbers that fall are a score, "3-0", or a code, "78-17".
func (t *speller) dashWord(end int) string {
	next := t.scan(end)
	after := strings.TrimLeft(t.from(next.end)[:min(2, len(t.s)-next.end)], " ")
	switch from, to := atoiShort(t.read.whole), atoiShort(next.whole); {
	case strings.HasPrefix(after, "=") && from >= to, strings.Contains(t.s[t.i:end], minusSign):
		return " " + t.g.minus + " "
	case t.read.end != t.i || t.read.frac != "" || next.frac != "" || from < to,
		len(t.read.whole) == 4 && len(next.whole) == 2,                    // 1990-95
		t.g.hourMark != nil && t.g.hourMark.MatchString(t.from(next.end)): // 22-6 Uhr
		return " " + t.g.to + " "
	}
	t.labelled = end
	if atoiShort(t.read.whole) < highestScore && t.g.score != "" {
		return " " + t.g.score + " "
	}
	return " "
}

// betweenNumbers reads "10 – 20", "10 - 20" and "10 cm x 20 cm".
func (t *speller) betweenNumbers() bool {
	if t.spoken != t.i || t.i == 0 {
		return false
	}
	for _, sign := range []string{" – ", " - ", " − ", " x ", " · "} {
		end := t.i + len(sign)
		if !strings.HasPrefix(t.s[t.i:], sign) || !isDigit(t.at(end)) {
			continue
		}
		words := " " + t.g.signs['×'] + " "
		if strings.ContainsAny(sign, "-–−") {
			words = t.dashWord(end)
		}
		t.say(words, end)
		return true
	}
	return false
}

// slash reads "120 g/km", "5 l/100 km", "24h/24" and "Lei 8.078/1990".
func (t *speller) slash() bool {
	next := t.i + 1
	digits := t.s[next:t.digitsEnd(next)]
	first, _ := utf8.DecodeRuneInString(t.from(next))
	switch {
	case t.spoken != t.i || t.i == 0:
		return false
	case t.read.end == t.i && isRecent(digits):
		t.say(" ", next)
	case t.read.end == t.i && t.read.frac != "" && digits != "": // 7,5/10
		t.say(" "+t.g.over+" ", next)
	case t.measured != t.i:
		return false
	case digits != "" && digits == t.read.whole:
		t.say(" "+t.g.over+" ", next)
	case digits == "100":
		t.say(" "+t.g.per+" ", next)
	case !unicode.IsLetter(first):
		return false
	default:
		if key := longest(t.g.units, t.from(next)); key != "" {
			t.say(" "+t.g.per+" "+t.g.units[key].one, next+len(key))
			t.measured = t.i
			return true
		}
		t.say(" "+t.g.per+" ", next)
	}
	return true
}

// shortForm writes out "Nr." before a number.
func (t *speller) shortForm() bool {
	if before, _ := utf8.DecodeLastRuneInString(t.s[:t.i]); isWord(before) {
		return false
	}
	key := longest(t.g.shortForms, t.s[t.i:])
	end := t.i + len(key)
	if key == "" || !isDigit(firstByte(strings.TrimLeft(t.from(end), " "))) {
		return false
	}
	t.say(t.g.shortForms[key], end)
	t.labelled = end
	return true
}

func firstByte(s string) byte {
	if s == "" {
		return 0
	}
	return s[0]
}

func (t *speller) sign() bool {
	r, n := utf8.DecodeRuneInString(t.s[t.i:])
	words := t.g.signs[r]
	if r == '·' {
		words = t.g.signs['×']
	}
	if (r == '^' || r == '·') && (t.spoken != t.i || !isDigit(t.at(t.i+1)) && t.at(t.i+1) != '-' && !strings.HasPrefix(t.s[t.i+1:], minusSign)) {
		return false
	}
	switch r {
	case '%':
		words = t.g.percent
	case '‰':
		words = t.g.permille
	}
	if words == "" {
		return false
	}
	t.say(words, t.i+n)
	if next, _ := utf8.DecodeRuneInString(t.from(t.i)); isWord(next) {
		t.b.WriteByte(' ')
		t.last = ' '
	}
	return true
}
