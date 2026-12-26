package text

import (
	"strings"
	"testing"
)

const benchSize = 50_000

// benchTexts are ordinary and unkind texts of 50,000 characters.
var benchTexts = []struct{ name, unit string }{
	{"prose", "The committee met on Tuesday, March 5, 2024 to discuss the $4.5 million budget. “We’re late,” said Dr. Osterholm, and nobody at N.A.S.A. disagreed. See https://example.com/plan for more. [laugh] Then everyone went home, tired but fairly happy, by 5 p.m. or so.\n\n"},
	{"unpunctuated", "and then we walked on along the river until it was dark "},
	{"digits", "1234 5-6 $7 8/9 10:30 "},
	{"brackets", "["},
	{"angles", "<a"},
	{"dashes", "1 - "},
	{"one word", "abcdefghij"},
	{"picture as text", "iVBORw0KGgo/AAAA+NSUhEUgA"},
	{"numbers without spaces", "1,2,"},
	{"unknown words", "zqxv%d "},
	{"Chinese", "今天天气很好，我们去公园吧。"},
	{"emoji", "😀👍🏽 "},
	{"capitals", "THIS IS LOUD FBI "},
}

func benchText(unit string) string {
	if strings.Contains(unit, "%d") {
		var b strings.Builder
		for i := 0; b.Len() < benchSize; i++ {
			b.WriteString(strings.Replace(unit, "%d", letters(i), 1))
		}
		return b.String()
	}
	return strings.Repeat(unit, benchSize/len([]rune(unit)))
}

func letters(i int) string {
	s := ""
	for ; i > 0; i /= 26 {
		s += string(rune('a' + i%26))
	}
	return s
}

func BenchmarkCheck(b *testing.B) {
	for _, bt := range benchTexts {
		src, o := benchText(bt.unit), testOptions()
		b.Run(bt.name, func(b *testing.B) {
			for b.Loop() {
				Check(src, o)
			}
		})
	}
}

func BenchmarkPlan(b *testing.B) {
	src, o := benchText(benchTexts[0].unit), testOptions()
	for b.Loop() {
		Plan(src, o)
	}
}
