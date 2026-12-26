package supertonic

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The makers prepare every text like this before the model sees it. The rules
// and their order are those of py/helper.py in github.com/supertone-inc/supertonic
// (MIT, Copyright (c) 2025 Supertone Inc.). "e.g." and "i.e." are only spelled
// out where the text can be English.

var plainSymbols = strings.NewReplacer(
	"–", "-", "\u2010", "-", "—", "-", // U+2011 has become U+2010 before
	// Not in the makers' list, although German, Polish and Czech begin a quotation
	// with them.
	"„", `"`, "‟", `"`, "‚", "'", "‛", "'",
	"“", `"`, "”", `"`, "‘", "'", "’", "'", "´", "'", "`", "'",
	"¯", " ", "_", " ", "[", " ", "]", " ", "|", " ", "/", " ", "#", " ", "→", " ", "←", " ",
	"♥", "", "☆", "", "♡", "", "©", "", `\`, "",
)

// closing holds the marks that can end a text. Others get a full stop.
const closing = `.!?;:,'")]}…。」』】〉》›»`

// letters takes a text apart into the characters that the model was trained on:
// ñ becomes n and a tilde, and 한 becomes three letters.
func letters(text string) string { return norm.NFKD.String(text) }

// prepare returns what the model is given for text, apart from the marks for
// the language.
func prepare(text, language string) string {
	t := strings.Map(func(r rune) rune {
		if isPicture(r) {
			return -1
		}
		return r
	}, letters(text))
	t = plainSymbols.Replace(t)
	t = strings.ReplaceAll(t, "@", " at ")
	if language == "en" || language == unsure {
		t = strings.ReplaceAll(t, "e.g.,", "for example, ")
		t = strings.ReplaceAll(t, "i.e.,", "that is, ")
	}
	for _, mark := range []string{",", ".", "!", "?", ";", ":", "'"} {
		t = strings.ReplaceAll(t, " "+mark, mark)
	}
	t = single(single(t, '"'), '\'')
	t = strings.Join(strings.FieldsFunc(t, isSpace), " ")
	if last, _ := utf8.DecodeLastRuneInString(t); !strings.ContainsRune(closing, last) {
		t += "."
	}
	return t
}

func isPicture(r rune) bool {
	return r >= 0x1F300 && r <= 0x1F64F || r >= 0x1F680 && r <= 0x1FAFF || r >= 0x2600 && r <= 0x27BF || r >= 0x1F1E6 && r <= 0x1F1FF
}

// isSpace counts the four separators that Python does too.
func isSpace(r rune) bool { return unicode.IsSpace(r) || r >= 0x1C && r <= 0x1F }

// single shortens runs of a character to one.
func single(s string, c rune) string {
	before := rune(-1)
	return strings.Map(func(r rune) rune {
		repeated := r == c && before == c
		before = r
		if repeated {
			return -1
		}
		return r
	}, s)
}

// marked tells the model which language to speak. The marks are ordinary
// characters to it.
func marked(text, language string) string {
	return "<" + language + ">" + text + "</" + language + ">"
}

// indexer holds the number of every character, or -1 (unicode_indexer.json).
type indexer []int64

// split drops the characters without a number from a text, and returns each of
// them once. The makers' code passes -1 on for them, which the model takes for
// the last character of its list. Line breaks and the like become spaces, so
// that they still separate words.
func (x indexer) split(text string) (known string, unknown []rune) {
	known = strings.Map(func(r rune) rune {
		if int(r) < len(x) && x[r] >= 0 {
			return r
		}
		if isSpace(r) {
			return ' '
		}
		if !slices.Contains(unknown, r) {
			unknown = append(unknown, r)
		}
		return -1
	}, text)
	return known, unknown
}

// ids returns the numbers of a text that split has returned.
func (x indexer) ids(known string) []int64 {
	var out []int64
	for _, r := range known {
		out = append(out, x[r])
	}
	return out
}
