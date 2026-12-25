package enginekit

import (
	"slices"
	"strings"
	"unicode"
)

// alphabets lists the languages that are written with other letters than Latin.
var alphabets = map[string][]*unicode.RangeTable{
	"ar": {unicode.Arabic}, "fa": {unicode.Arabic}, "ur": {unicode.Arabic},
	"be": {unicode.Cyrillic}, "bg": {unicode.Cyrillic}, "kk": {unicode.Cyrillic}, "ky": {unicode.Cyrillic},
	"mk": {unicode.Cyrillic}, "ru": {unicode.Cyrillic}, "tt": {unicode.Cyrillic}, "uk": {unicode.Cyrillic},
	"sr": {unicode.Cyrillic, unicode.Latin},
	"hi": {unicode.Devanagari}, "mr": {unicode.Devanagari}, "ne": {unicode.Devanagari},
	"am": {unicode.Ethiopic},
	"bn": {unicode.Bengali},
	"el": {unicode.Greek},
	"gu": {unicode.Gujarati},
	"he": {unicode.Hebrew},
	"hy": {unicode.Armenian},
	"ja": {unicode.Han, unicode.Hiragana, unicode.Katakana},
	"ka": {unicode.Georgian},
	"kn": {unicode.Kannada},
	"ko": {unicode.Hangul},
	"ml": {unicode.Malayalam},
	"si": {unicode.Sinhala},
	"ta": {unicode.Tamil},
	"te": {unicode.Telugu},
	"th": {unicode.Thai},
	"zh": {unicode.Han},
}

// UnknownToEspeak returns the letters and digits of text, each once, that
// espeak-ng cannot read out in a language given as a BCP 47 code. For those it
// says something like "Chinese letter", or nothing.
//
// Latin letters work in every language, and Greek ones are read by name.
// Symbols are not looked at, because espeak-ng knows the names of most of them.
func UnknownToEspeak(language, text string) []rune {
	base, _, _ := strings.Cut(strings.ToLower(language), "-")
	own := alphabets[base]
	var out []rune
	for _, r := range text {
		if r >= 0x80 && !readable(r, own) && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// isStyled reports letters in a fancy style, which espeak-ng reads as codes or
// skips: 𝓗, Ⓗ and ʜ.
func isStyled(r rune) bool {
	return r >= 0x1D400 && r <= 0x1D7FF || r >= 0x24B6 && r <= 0x24E9 || strings.ContainsRune("ᴀʙᴄᴅᴇꜰɢʜɪᴊᴋʟᴍɴᴏᴘʀꜱᴛᴜᴠᴡʏᴢ", r)
}

func readable(r rune, own []*unicode.RangeTable) bool {
	switch {
	case isStyled(r):
		return false
	case !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsDigit(r):
		return true
	case r >= '０' && r <= 'ｚ': // full width
		return false
	case r >= '٠' && r <= '٩': // Unicode does not count these as Arabic
		return slices.Contains(own, unicode.Arabic)
	case unicode.In(r, unicode.Common, unicode.Inherited):
		return !unicode.IsDigit(r)
	}
	return unicode.In(r, unicode.Latin, unicode.Greek) || unicode.In(r, own...)
}
