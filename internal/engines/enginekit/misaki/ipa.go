package misaki

import (
	"regexp"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
)

// espeak-ng puts this between the letters of one sound, so that "tʃ" in "chat"
// differs from "t" and "ʃ" in "hotshot".
const tie = '^'

// diphthongs are the sounds that misaki writes with one letter.
var diphthongs = replacements{
	"a^ɪ", "I", "a^ʊ", "W", "d^z", "ʣ", "d^ʒ", "ʤ", "e^ɪ", "A", "o^ʊ", "O",
	"ə^ʊ", "Q", "s^s", "S", "t^s", "ʦ", "t^ʃ", "ʧ", "ɔ^ɪ", "Y",
}

var (
	espeakEnglish = replacements{
		"ʔˌn\u0329", "ʔn", "ʔn\u0329", "ʔn", "a^ɪ", "I", "a^ʊ", "W", "d^ʒ", "ʤ", "e^ɪ", "A", "t^ʃ", "ʧ", "ɔ^ɪ", "Y",
		"ə^l", "ᵊl", "ʲo", "jo", "ʲə", "jə", "e", "A", "ʲ", "", "ɚ", "əɹ", "r", "ɹ", "x", "k", "ç", "k", "ɐ", "ə",
		"ɬ", "l", "\u0303", "",
	}
	espeakBritish  = replacements{"e^ə", "ɛː", "iə", "ɪə", "ə^ʊ", "Q"}
	espeakAmerican = replacements{"o^ʊ", "O", "ɜːɹ", "ɜɹ", "ɜː", "ɜɹ", "ɪə", "iə", "ː", ""}
	espeakLast     = replacements{"ɹɹ", "ɹ", "o", "ɔ", "ɾ", "T", "ʔ", "t", "^", ""}

	// syllabic is a consonant that forms a syllable, as in "button".
	syllabic = regexp.MustCompile("(\\S)\u0329")
)

// fromEspeakEnglish turns espeak-ng's sounds for an English word into misaki's.
func fromEspeakEnglish(ipa string, british bool) string {
	ipa = espeakEnglish.apply(ipa)
	ipa = syllabic.ReplaceAllString(ipa, "ᵊ$1")
	ipa = strings.ReplaceAll(ipa, "\u0329", "")
	if british {
		ipa = espeakBritish.apply(ipa)
	} else {
		ipa = espeakAmerican.apply(ipa)
	}
	return strings.TrimSpace(espeakLast.apply(ipa))
}

// People write ordinary IPA, without ties.
var (
	written = replacements{
		"aɪ", "I", "aʊ", "W", "eɪ", "A", "oʊ", "O", "əʊ", "Q", "ɔɪ", "Y", "dʒ", "ʤ", "tʃ", "ʧ",
		"dz", "ʣ", "ts", "ʦ",
	}
	writtenInEnglish = replacements{
		"ʣ", "dz", "ʦ", "ts", "ɝ", "ɜɹ", "ɚ", "əɹ", "r", "ɹ", "e", "ɛ", "o", "ɔ", "x", "k",
	}
	writtenBritish  = replacements{"O", "Q", "æ", "a"}
	writtenAmerican = replacements{"Q", "O", "ɜːɹ", "ɜɹ", "ɜː", "ɜɹ", "ː", "", "ɒ", "ɑ", "a", "ɑ"}
)

// writtenIPA prepares sounds that a person wrote. misaki's own letters, such as
// "A" in "kˈAk", stay as they are.
func writtenIPA(ipa string) string { return written.apply(enginekit.CleanIPA(ipa)) }

func writtenEnglish(ipa string, british bool) string {
	ipa = writtenInEnglish.apply(writtenIPA(ipa))
	ipa = syllabic.ReplaceAllString(ipa, "ᵊ$1")
	if british {
		return writtenBritish.apply(ipa)
	}
	return writtenAmerican.apply(ipa)
}
