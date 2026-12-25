package spoken

import (
	"strings"
	"unicode"
)

// buffer is the text that was written so far.
type buffer struct{ text []rune }

func (b *buffer) last() rune {
	if len(b.text) == 0 {
		return none
	}
	return b.text[len(b.text)-1]
}

// cut removes the last n characters.
func (b *buffer) cut(n int) { b.text = b.text[:len(b.text)-n] }

// tail counts the characters at the end that are of a kind.
func (b *buffer) tail(is func(rune) bool) int {
	n := 0
	for n < len(b.text) && is(b.text[len(b.text)-1-n]) {
		n++
	}
	return n
}

// put writes a character. A full stop or comma replaces the spaces and symbols
// before it, so that ". ," never comes out.
func (b *buffer) put(c rune) {
	if c == '.' || c == ',' {
		for len(b.text) > 0 && b.yields() {
			b.cut(1)
		}
	}
	b.text = append(b.text, c)
}

// yields reports whether the last character goes away before a full stop.
func (b *buffer) yields() bool {
	switch c := b.last(); c {
	case '"', '\'', '@', '+', '%', '#', '&':
		return false
	case '$': // belongs to an amount
		return len(b.text) < 2 || !isDigit(b.text[len(b.text)-2])
	default:
		return unicode.IsSpace(c) || isSymbol(c)
	}
}

func (b *buffer) write(s string) {
	for _, c := range s {
		b.put(c)
	}
}

// space makes sure that a space follows, except at the start.
func (b *buffer) space() {
	if len(b.text) > 0 && !unicode.IsSpace(b.last()) {
		b.put(' ')
	}
}

func (b *buffer) trim() { b.cut(b.tail(unicode.IsSpace)) }

// say writes words with a space on both sides.
func (b *buffer) say(words string) {
	b.space()
	b.write(words)
	b.space()
}

func (b *buffer) word() string {
	return string(b.text[len(b.text)-b.tail(func(c rune) bool { return !unicode.IsSpace(c) }):])
}

// endsWithOne reports "1", but not "21" or "0.1".
func (b *buffer) endsWithOne() bool {
	t := b.text[:len(b.text)-b.tail(unicode.IsSpace)]
	n := len(t)
	return n > 0 && t[n-1] == '1' && (n == 1 || !isDigit(t[n-2]) && t[n-2] != '.' && t[n-2] != ',')
}

// endsWithN reports the N of "N°" or "n.°".
func (b *buffer) endsWithN() bool {
	t := b.text
	if b.last() == '.' {
		t = t[:len(t)-1]
	}
	n := len(t)
	return n > 0 && (t[n-1] == 'n' || t[n-1] == 'N') && (n == 1 || !isWord(t[n-2]))
}

func (b *buffer) endsWithDigitAndSpace() bool {
	n := b.tail(unicode.IsSpace)
	return n > 0 && n < len(b.text) && isDigit(b.text[len(b.text)-1-n])
}

// endsWithUnit reports a number and a word, such as "5 m" or "5m".
func (b *buffer) endsWithUnit() bool {
	t := b.text[:len(b.text)-b.tail(isLatin)]
	if n := len(t); n > 0 && t[n-1] == ' ' {
		t = t[:n-1]
	}
	return len(t) > 0 && isDigit(t[len(t)-1])
}

// endsWithNumber reports a whole number, or one with up to 3 digits on both
// sides of the point.
func (b *buffer) endsWithNumber() bool {
	word := b.word()
	whole, part, hasPoint := strings.Cut(word, ".")
	if !hasPoint {
		return isNumber(word)
	}
	return isNumber(whole) && isNumber(part) && len(whole) <= 3 && len(part) <= 3
}
