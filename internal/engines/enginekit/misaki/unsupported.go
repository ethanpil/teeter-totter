package misaki

import (
	"slices"
	"strings"
	"unicode"

	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
)

// silentSymbols are the ones that espeak-ng leaves out without a word, which
// differs by language. TestSilentSymbols compares the list with espeak-ng.
var silentSymbols = map[string]string{
	"es":    `<>¢¥¾×÷₹₽→←∞≤≥√∑‰№\`,
	"fr":    `<=>§₹₽→←∞≤≥√∑‰№#/\`,
	"it":    `<>¢¥×÷₽`,
	"pt-br": `<>₹₽≤≥√∑‰#/\`,
	"hi":    `<>¢£¥§°¾×÷€₹₽→←∞≤≥√∑‰№`,
	"de":    `<>©®₽‰*/`,
	"ru":    `<>¢£¥§°¾×÷€₹₽→←∞≤≥√∑‰`,
}

// Unsupported returns the characters of text that a language (named as in New)
// has no sound for. It needs nothing to be loaded.
func Unsupported(language, text string) []rune {
	out := enginekit.UnknownToEspeak(language, text)
	for _, c := range text {
		if isSilent(language, c) && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// isSilent reports symbols that stand for a word but are left out.
func isSilent(language string, c rune) bool {
	if language != accentUS && language != accentGB {
		return strings.ContainsRune(silentSymbols[language], c)
	}
	// The English dictionaries have no symbols. The app has usually put words in
	// their place already.
	return strings.ContainsRune("%&@#*§¶‰", c) || unicode.IsSymbol(c) && !strings.ContainsRune("^`|~", c)
}
