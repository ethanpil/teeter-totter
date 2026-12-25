// Package spoken writes numbers, symbols, dates and addresses in English the way
// Phonon learned to read them: "$4.59" becomes "4 dollars and 59 cents".
//
// It is a port of the English rules of github.com/gradium-ai/xn-ptts (commit
// 1102157, MIT or Apache License 2.0). The model was trained on text in this
// form, so the port follows them exactly, including a few odd ones: "$1" becomes
// "1 dollars". Tests compare it with the output of the original.
package spoken

import (
	"strings"
	"unicode"
)

// English rewrites a text. It goes over the characters first and then over the
// words.
func English(text string) string {
	text = readCharacters(text)
	if cut, ok := strings.CutSuffix(text, ","); ok {
		text = strings.TrimRightFunc(cut, unicode.IsSpace)
	}
	text = strings.TrimRight(readWords(text), `"`)
	if cut, ok := strings.CutSuffix(text, "'"); ok && cut != "" && strings.ContainsRune(".!?,;", last(cut)) {
		text = cut
	}
	return text
}
