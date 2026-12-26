package text

import (
	"strings"
	"unicode"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// Seconds per character at normal speed. Spaces count for scripts that use
// them. The figures are averages; voices differ by about a quarter.
const (
	secondsPerLetter = 0.064
	secondsPerDigit  = 0.35 // "7" is a whole word
	secondsPerHan    = 0.22
	secondsPerKana   = 0.13
	secondsPerHangul = 0.15
	secondsPerPause  = 0.25 // at the end of a sentence
	secondsPerTag    = 1.0
)

// slowScripts lists languages whose letters take longer than average, mostly
// because vowels are not written. Measured on clips from Piper and Kokoro.
var slowScripts = map[string]float64{"ar": 1.35, "fa": 1.2, "ur": 1.2, "he": 1.4, "hi": 1.5, "ru": 1.15, "th": 1.15}

// Estimate guesses the length of the audio in seconds, pauses included. speed
// is 1 for normal and 2 for twice as fast. sentencePause is the silence that the
// model itself adds between the sentences of a section.
func Estimate(sections []Section, languageCode string, speed, sentencePause float64) float64 {
	lang := newLanguage(languageCode)
	factor, ok := slowScripts[lang.base]
	if !ok {
		factor = 1
	}
	speech, silence := 0.0, 0.0
	for _, s := range sections {
		silence += s.PauseBefore + s.PauseAfter
		if sentencePause > 0 {
			silence += sentencePause * float64(lang.sentences(s.Text())-1)
		}
		for _, span := range s.Spans {
			speech += spanSeconds(span)
		}
	}
	if speed <= 0 {
		speed = 1
	}
	return speech*factor/speed + silence
}

// sentences counts what is spoken as a sentence, at least 1.
func (l language) sentences(s string) int {
	n := 0
	for s != "" {
		end := l.sentenceEnd(s, 0)
		if strings.ContainsFunc(s[:end], isWordRune) {
			n++
		}
		s = s[end:]
	}
	return max(1, n)
}

func spanSeconds(s core.Span) float64 {
	if s.Tag != "" {
		return secondsPerTag
	}
	total := 0.0
	for _, r := range s.Text + s.Word {
		switch {
		case r < 0x80 && isASCIILetter(byte(r)), r == ' ':
			total += secondsPerLetter
		case endsSentence(r):
			total += secondsPerPause
		case unicode.IsDigit(r):
			total += secondsPerDigit
		case unicode.Is(unicode.Han, r):
			total += secondsPerHan
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			total += secondsPerKana
		case unicode.Is(unicode.Hangul, r):
			total += secondsPerHangul
		case unicode.IsLetter(r), unicode.IsMark(r) && !unicode.Is(unicode.Arabic, r) && !unicode.Is(unicode.Hebrew, r):
			total += secondsPerLetter
		}
	}
	return total
}
