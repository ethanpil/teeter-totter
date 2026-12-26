package qwen

import (
	"math"
	"regexp"
	"strings"
	"unicode"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// text is one part, ready for the language model.
type text struct {
	words string
	ids   []int64
	size  size
}

func (t tokenizer) read(words string, tidy bool) text {
	if tidy {
		words = calm(strings.TrimSpace(words))
	}
	return text{words: words, ids: t.encode(words), size: measure(words)}
}

// instruction returns what the model reads first: a message with the wishes of a
// person. There is none when they wish for nothing.
func (t tokenizer) instruction(s string) []int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return append(append([]int64{messageStart}, t.encode("user\n"+s)...), messageEnd, newline)
}

var dots = regexp.MustCompile(`(?:\.{3,}|…+)(?:\s+(?:\.{2,}|…+))+|\.{4,}`)

// calm leaves one ellipsis of several in a row. At "... ..." the model laughs or
// stammers.
func calm(s string) string { return dots.ReplaceAllString(s, "...") }

// size is what the length of the speech depends on.
type size struct {
	letters int // also blanks and signs
	wide    int // letters that stand for a syllable or more
	digits  int // of the letters
}

func measure(s string) size {
	var n size
	for _, r := range s {
		switch {
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			n.wide++
		case unicode.IsDigit(r):
			n.digits++
			fallthrough
		default:
			n.letters++
		}
	}
	return n
}

// frames is the length of the speech when letters take so many frames each. Each
// digit is a word or more.
func (n size) frames(letter, wide, digit float64) float64 {
	return letter*float64(n.letters) + wide*float64(n.wide) + digit*float64(n.digits)
}

// Speech for a letter takes 0.6 to 1.4 frames, 1.7 when it is to be slow and sad, and
// 2 to 3.5 for a letter of Chinese, Japanese or Korean. When the model said something
// twice or lost its way, it took 2.6 and more.
const (
	enoughToJudge = 40   // letters
	mostFrames    = 2048 // the makers' own limit
)

// usual is the length to expect, on the long side, in frames.
func (n size) usual() int { return min(mostFrames, int(n.frames(1.3, 3.3, 5))+10) }

// most is where the model is stopped.
func (n size) most(times float64) int {
	return min(mostFrames, int(math.Ceil(times*(40+n.frames(2.5, 6, 10)))))
}

// tooLong reports speech that is so long that something else was probably said.
func (n size) tooLong(frames int) bool {
	return n.letters+n.wide >= enoughToJudge && float64(frames) > n.frames(2.2, 4.5, 7)
}

func speakable(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) })
}

// unsupported returns the letters, each once, of scripts that none of the languages
// of the model has.
func unsupported(_ *core.ModelSpec, _ core.Choice, s string) []rune {
	var out []rune
	seen := map[rune]bool{}
	for _, r := range s {
		if unicode.IsLetter(r) && !seen[r] && !unicode.In(r, unicode.Latin, unicode.Cyrillic, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Common) {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}
