package supertonic

import (
	"strings"
	"unicode"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// parts divides a text at its sound tags. In the middle of a text the model
// leaves most sounds out. A laugh works best as a part of its own. The other
// sounds work best behind some words, and alone their names are read aloud.
func parts(spans []core.Span, language string) []string {
	var out []string
	words, sounds := "", ""
	end := func() {
		if strings.Contains(sounds, laugh) {
			out = append(out, words, sounds)
		} else {
			out = append(out, words+" "+sounds)
		}
		words, sounds = "", ""
	}
	for _, s := range spans {
		if s.Tag != "" {
			sounds += strings.Repeat(s.Tag+" ", times(s.Tag, language))
			continue
		}
		text := core.Input{Spans: []core.Span{s}}.Text()
		if sounds != "" {
			marks := leadingMarks(text)
			words, text = words+text[:marks], text[marks:]
			alone := !speakable(words) && !strings.Contains(sounds, laugh)
			switch {
			case alone:
				words, sounds = sounds+words, ""
			case speakable(text):
				end()
			}
		}
		words += text
	}
	end()
	return out
}

const laugh, sigh = "<laugh>", "<sigh>"

// times says how often a tag is written to have its effect. Once is hardly ever
// enough. More than one sigh is read aloud, except in Japanese and Korean.
func times(tag, language string) int {
	if tag == sigh && language != "ja" && language != "ko" {
		return 1
	}
	return 3
}

// leadingMarks measures the marks that belong to the words before a tag, as in
// "Really [laugh]? Yes."
func leadingMarks(s string) int {
	return len(s) - len(strings.TrimLeft(s, ".,;:!?…。、！？"))
}

func speakable(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) })
}
