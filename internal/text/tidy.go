package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// tidyEnglish writes numbers, dates, prices, shortened words, addresses and
// symbols the way they are said. It walks through s once: at every position the
// first rule that fits writes its words, anything else is copied. That way no
// rule can disturb the output of another, and nothing is lost or said twice.
func tidyEnglish(s string, l language) string {
	t := tidier{s: plainForms(s), american: l.american()}
	if !t.american {
		t.and = " and"
	}
	t.b.Grow(len(s) + len(s)/8)
	for t.i < len(t.s) {
		t.step()
	}
	return t.b.String()
}

type tidier struct {
	numberSpeaker
	american bool // March 5 rather than the 5th of March for 3/5
	s        string
	i        int // next byte to read
	b        strings.Builder
	last     rune // last character written
	spoken   bool // it was written by say
	dateEnd  int  // where the last date written in numbers ended
	manyEnd  int  // where the last decade, such as "the 60s", ended
	verseEnd int  // where the last verse, such as "John 3:16", ended
	monthDue int  // where the second month of a range such as "Jan–Mar" starts
	shout    int  // words in capitals before this position are shouted

	joined     int // where the next number of an amount such as "10x15 cm" starts
	joinedFrom int // where that amount begins
	quotes     int // quotation marks before quotesTo, without those that mean inches
	quotesTo   int
	inchEnd    int // where the last size such as `27"` ended
}

// say writes words in place of what is read, kept apart from their neighbours.
// The reading position moves to end.
func (t *tidier) say(words string, end int) {
	if words != "" {
		if isWordRune(t.last) && isWordRune(firstRune(words)) {
			t.b.WriteByte(' ')
		}
		t.b.WriteString(words)
		t.last, t.spoken = lastRune(words), true
	}
	t.i = end
}

// copy writes the source up to end unchanged.
func (t *tidier) copy(end int) {
	part := t.s[t.i:end]
	if part == "" {
		return
	}
	if t.spoken && isWordRune(t.last) && isWordRune(firstRune(part)) {
		t.b.WriteByte(' ')
	}
	t.b.WriteString(part)
	t.last, t.spoken = lastRune(part), false
	t.i = end
}

// before is the character in the source just before the reading position.
func (t *tidier) before() rune { return lastRune(t.s[:t.i]) }

// recent is the last bit of source before the reading position, enough to look
// for a word or two.
func (t *tidier) recent() string { return t.s[max(0, t.i-30):t.i] }

// continues reports whether only a word such as "to" or "and" stands between
// end, where something was read, and the reading position.
func (t *tidier) continues(end int) bool {
	if end == 0 || t.i-end > 10 {
		return false
	}
	switch strings.TrimSpace(t.s[end:t.i]) {
	case "to", "through", "and", "or", "-", "–", ",", ", and", ", or":
		return true
	}
	return false
}

// at returns the source byte at j, or 0 past the end.
func (t *tidier) at(j int) byte {
	if j < 0 || j >= len(t.s) {
		return 0
	}
	return t.s[j]
}

func (t *tidier) step() {
	c := t.s[t.i]
	before := t.before()
	if !isWordRune(before) && before != '.' && c > ' ' && t.address() {
		return
	}
	switch {
	case isASCIILetter(c), c >= utf8.RuneSelf && startsWord(firstRune(t.s[t.i:])):
		t.word()
	case isDigit(c):
		t.number()
	case c == ' ' || c == '\n':
		t.copy(t.i + 1)
	case c >= utf8.RuneSelf && isUnspaced(firstRune(t.s[t.i:])):
		_, n := utf8.DecodeRuneInString(t.s[t.i:])
		t.copy(t.i + n)
	case c == ',' && t.spoken && isDigit(t.at(t.i+1)): // 1,2,3
		t.copyAs(", ", t.i+1)
	default:
		t.symbol()
	}
}

// startsWord reports letters outside ASCII that begin a word, as in "École", and
// are not symbols such as π.
func startsWord(r rune) bool {
	return unicode.IsLetter(r) && !isUnspaced(r) && symbolWords[r] == "" && !unicode.Is(unicode.Greek, r)
}

// wordEnd returns the end of the word that starts at i. Apostrophes inside a
// word belong to it.
func wordEnd(s string, i int) int {
	for i < len(s) {
		r, n := utf8.DecodeRuneInString(s[i:])
		apostrophe := (r == '\'' || r == '’') && unicode.IsLetter(firstRune(s[i+n:]))
		if !unicode.IsLetter(r) && !unicode.IsMark(r) && !apostrophe {
			break
		}
		i += n
	}
	return i
}

// wordBefore returns the word that ends at or just before i.
func wordBefore(s string, i int) string {
	s = strings.TrimRight(s[:i], " ")
	from := len(s)
	for from > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:from])
		if !unicode.IsLetter(r) && r != '\'' {
			break
		}
		from -= n
	}
	return s[from:]
}

// wordAfterSpace returns the word that follows a space at j, or "".
func (t *tidier) wordAfterSpace(j int) (word string, end int) {
	if t.at(j) != ' ' {
		return "", j
	}
	end = wordEnd(t.s, j+1)
	return t.s[j+1 : end], end
}

func (t *tidier) nextIsUpper(j int) bool {
	return unicode.IsUpper(firstRune(strings.TrimLeft(t.s[min(j, len(t.s)):], " ")))
}

func (t *tidier) nextIsDigit(j int) bool {
	return isDigit(firstByte(strings.TrimLeft(t.s[min(j, len(t.s)):], " ")))
}

func firstByte(s string) byte {
	if s == "" {
		return 0
	}
	return s[0]
}

// afterStop returns the position after the full stop at j, unless that full
// stop also ends the sentence and has to stay.
func (t *tidier) afterStop(j int) int {
	if t.at(j) != '.' || strings.Trim(t.s[j+1:], " \n\"')]") == "" {
		return j
	}
	return j + 1
}

// plainForms replaces typographic variants with the plain characters that the
// rules expect.
func plainForms(s string) string {
	if isPlainASCII(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	before := rune(0)
	for _, r := range s {
		switch {
		case r < utf8.RuneSelf:
			b.WriteRune(r)
		case r >= 0xFF01 && r <= 0xFF5E: // full width
			b.WriteRune(r - 0xFEE0)
		case r >= '₀' && r <= '₉':
			b.WriteRune(r - '₀' + '0')
		case unicode.IsDigit(r): // ١٢٣
			b.WriteByte('0' + digitValue(r))
		default:
			plain, ok := plainForm[r]
			switch {
			case !ok:
				b.WriteRune(r)
			case strings.Contains(plain, "/") && unicode.IsDigit(before): // 1½
				b.WriteString(" " + plain)
			default:
				b.WriteString(plain)
			}
		}
		before = r
	}
	return b.String()
}

// digitValue relies on Unicode, which keeps the digits of a script together, in
// order and in tens.
func digitValue(r rune) byte {
	n := 0
	for unicode.IsDigit(r - 1) {
		r--
		n++
	}
	return byte(n % 10)
}

var plainForm = map[rune]string{
	'’': "'", '‘': "'", '‚': "'", '‛': "'", '′': "'", '‹': "'", '›': "'", '´': "'",
	'“': `"`, '”': `"`, '„': `"`, '‟': `"`, '«': `"`, '»': `"`, '″': `"`,
	'½': "1/2", '⅓': "1/3", '⅔': "2/3", '¼': "1/4", '¾': "3/4", '⅕': "1/5", '⅖': "2/5", '⅗': "3/5",
	'⅘': "4/5", '⅙': "1/6", '⅚': "5/6", '⅛': "1/8", '⅜': "3/8", '⅝': "5/8", '⅞': "7/8", '⁄': "/",
	'℃': "°C", '℉': "°F", '№': "No. ", 'μ': "µ",
}
