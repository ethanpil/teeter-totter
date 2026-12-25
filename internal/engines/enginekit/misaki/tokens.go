package misaki

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// token is a word, a punctuation mark, or sounds that were written by a person.
type token struct {
	pieces []string // "forty", "-", "five"; empty for written sounds
	sounds string   // the written sounds
	space  bool     // white space follows
}

func (t token) isMark() bool {
	return len(t.pieces) == 1 && !startsWord(t.pieces[0])
}

// key is the word in small letters, "," for any punctuation, or "" for sounds.
func (t token) key() string {
	switch {
	case len(t.pieces) == 0:
		return ""
	case t.isMark():
		return ","
	}
	return strings.ToLower(t.pieces[0])
}

// tokenize cuts spans into tokens. written converts the sounds in IPA spans.
func tokenize(spans []core.Span, written func(string) string) []token {
	var out []token
	space := func() {
		if len(out) > 0 {
			out[len(out)-1].space = true
		}
	}
	for _, s := range spans {
		if s.IPA != "" {
			out = append(out, token{sounds: written(s.IPA)})
			continue
		}
		text := withoutAbbreviationDots(s.Text)
		for text != "" {
			word := strings.IndexFunc(text, func(r rune) bool { return !unicode.IsSpace(r) })
			if word != 0 {
				space()
			}
			if word < 0 {
				break
			}
			text = text[word:]
			end := strings.IndexFunc(text, unicode.IsSpace)
			if end < 0 {
				end = len(text)
			}
			out = append(out, group(pieces(text[:end]))...)
			text = text[end:]
		}
	}
	return out
}

// abbreviationDot finds the last dot of "the U.S. office", which is not a full
// stop because the sentence goes on.
var abbreviationDot = regexp.MustCompile(`\b((?:[A-Za-z]\.)+[A-Za-z])\.(\s+[a-z]|[,;:])`)

func withoutAbbreviationDots(s string) string {
	return abbreviationDot.ReplaceAllString(s, "$1$2")
}

// joiners keep the pieces around them in one word.
const joiners = "-_/'’‘"

// group puts pieces that form one word into one token.
func group(pieces []string) []token {
	var out []token
	var word []string
	flush := func() {
		if len(word) > 0 {
			out = append(out, token{pieces: word})
			word = nil
		}
	}
	for _, p := range pieces {
		if startsWord(p) || len(word) > 0 && strings.Contains(joiners, p) {
			word = append(word, p)
			continue
		}
		flush()
		out = append(out, token{pieces: []string{p}})
	}
	flush()
	return out
}

func startsWord(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r) || unicode.IsNumber(r)
}

// pieces cuts text without spaces into words, numbers and single symbols.
func pieces(chunk string) []string {
	var out []string
	c := []rune(chunk)
	for i := 0; i < len(c); {
		end := i + 1
		switch {
		case unicode.IsLetter(c[i]):
			end = wordEnd(c, i)
			out = append(out, splitCapitals(c[i:end])...)
		case unicode.IsDigit(c[i]):
			for end < len(c) && (unicode.IsDigit(c[end]) || strings.ContainsRune(",.", c[end]) && at(c, end+1, unicode.IsDigit)) {
				end++
			}
			out = append(out, string(c[i:end]))
		default:
			out = append(out, string(c[i]))
		}
		i = end
	}
	return out
}

func at(c []rune, i int, is func(rune) bool) bool { return i < len(c) && is(c[i]) }

// wordEnd finds the end of the word at c[i]: letters, accents, apostrophes
// inside the word, and the dots of "U.S." and "a.m".
func wordEnd(c []rune, i int) int {
	end := i + 1
	for end < len(c) && (unicode.IsLetter(c[end]) || unicode.IsMark(c[end]) || isApostrophe(c[end]) && at(c, end+1, unicode.IsLetter)) {
		end++
	}
	part := end - i // letters since the last dot
	for part < 3 && at(c, end, isDot) && at(c, end+1, unicode.IsLetter) {
		next := end + 1
		for at(c, next, unicode.IsLetter) {
			next++
		}
		if part = next - end - 1; part > 2 {
			break
		}
		end = next
	}
	return end
}

func isApostrophe(r rune) bool { return r == '\'' || r == '’' }
func isDot(r rune) bool        { return r == '.' }

// splitCapitals cuts "iPhone" into "i" and "Phone", and "HTMLParser" into
// "HTML" and "Parser".
func splitCapitals(word []rune) []string {
	var out []string
	from := 0
	for i := 1; i < len(word); i++ {
		if !unicode.IsUpper(word[i]) {
			continue
		}
		newWord := unicode.IsLower(word[i-1]) ||
			unicode.IsUpper(word[i-1]) && at(word, i+1, unicode.IsLower) && !slices.ContainsFunc(word[i:min(i+3, len(word))], func(r rune) bool { return r == '\'' })
		if newWord {
			out = append(out, string(word[from:i]))
			from = i
		}
	}
	return append(out, string(word[from:]))
}
