package spoken

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func isDigit(c rune) bool  { return c >= '0' && c <= '9' }
func isUpper(c rune) bool  { return c >= 'A' && c <= 'Z' }
func isLatin(c rune) bool  { return isUpper(c) || c >= 'a' && c <= 'z' }
func isPlain(c rune) bool  { return isLatin(c) || isDigit(c) }
func isSymbol(c rune) bool { return c > ' ' && c < 0x7F && !isPlain(c) }

// isLetter and isWord count like is_alphabetic and is_alphanumeric of Rust.
func isLetter(c rune) bool {
	return unicode.IsLetter(c) || unicode.In(c, unicode.Nl, unicode.Other_Alphabetic)
}
func isWord(c rune) bool { return isLetter(c) || unicode.IsNumber(c) }

func all(s string, is func(rune) bool) bool {
	return strings.IndexFunc(s, func(c rune) bool { return !is(c) }) < 0
}
func some(s string, is func(rune) bool) bool { return strings.IndexFunc(s, is) >= 0 }
func isNumber(s string) bool                 { return s != "" && all(s, isDigit) }

// none stands for "no character", before the start and after the end of a text.
const none rune = -1

func first(s string) rune {
	if s == "" {
		return none
	}
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

func last(s string) rune {
	if s == "" {
		return none
	}
	r, _ := utf8.DecodeLastRuneInString(s)
	return r
}

// marks can stand behind a word without belonging to it.
const marks = "!?.:,;…।॥،؟؛。、！？，"

func isMark(c rune) bool { return strings.ContainsRune(marks, c) }

// cutMarks divides "word?!" into "word" and "?!".
func cutMarks(word string) (body, end string) {
	body = strings.TrimRight(word, marks)
	return body, word[len(body):]
}
