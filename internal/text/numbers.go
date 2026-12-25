package text

import "strings"

var smallNumbers = strings.Fields(`zero one two three four five six seven eight nine ten eleven twelve thirteen
	fourteen fifteen sixteen seventeen eighteen nineteen`)

var tens = strings.Fields(`- - twenty thirty forty fifty sixty seventy eighty ninety`)

var scales = []string{"", " thousand", " million", " billion", " trillion", " quadrillion"}

const (
	longestNumber = 15 // digits with a name for their size
	longestPlain  = 9  // more than this without commas is a code, not a number
)

// numberSpeaker writes numbers as English words.
type numberSpeaker struct {
	and string // " and" in British style, "one hundred and five"
}

func (n numberSpeaker) belowThousand(v int) string {
	switch {
	case v < 20:
		return smallNumbers[v]
	case v < 100:
		if v%10 == 0 {
			return tens[v/10]
		}
		return tens[v/10] + "-" + smallNumbers[v%10]
	}
	s := smallNumbers[v/100] + " hundred"
	if v%100 != 0 {
		s += n.and + " " + n.belowThousand(v%100)
	}
	return s
}

// cardinal reads a string of digits. Codes, which start with zero or are very
// long, are read digit by digit.
func (n numberSpeaker) cardinal(digits string) string {
	if len(digits) > 1 && digits[0] == '0' || len(digits) > longestPlain {
		return spellDigits(digits)
	}
	return n.grouped(digits)
}

// grouped reads digits as one number, however they start.
func (n numberSpeaker) grouped(digits string) string {
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return "zero"
	}
	if len(digits) > longestNumber {
		return spellDigits(digits)
	}
	var parts []string
	for len(digits) > 0 {
		groups := (len(digits) - 1) / 3
		size := len(digits) - 3*groups
		if v := atoi(digits[:size]); v > 0 {
			word := n.belowThousand(v) + scales[groups]
			if groups == 0 && v < 100 && len(parts) > 0 && n.and != "" {
				word = "and " + word
			}
			parts = append(parts, word)
		}
		digits = digits[size:]
	}
	return strings.Join(parts, " ")
}

func spellDigits(digits string) string {
	words := make([]string, 0, len(digits))
	for i := range len(digits) {
		words = append(words, smallNumbers[digits[i]-'0'])
	}
	return strings.Join(words, " ")
}

// year reads four digits in pairs: "nineteen eighty-four".
func (n numberSpeaker) year(digits string) string {
	hi, lo := atoi(digits[:2]), atoi(digits[2:])
	switch {
	case hi%10 == 0 && lo < 10: // 2005
		return n.grouped(digits)
	case lo == 0:
		return n.belowThousand(hi) + " hundred"
	case lo < 10:
		return n.belowThousand(hi) + " oh " + smallNumbers[lo]
	}
	return n.belowThousand(hi) + " " + n.belowThousand(lo)
}

func (n numberSpeaker) ordinal(digits string) string {
	return lastWord(n.grouped(digits), func(w string) string {
		if o, ok := oddOrdinals[w]; ok {
			return o
		}
		if stem, ok := strings.CutSuffix(w, "y"); ok {
			return stem + "ieth"
		}
		return w + "th"
	})
}

var oddOrdinals = map[string]string{
	"one": "first", "two": "second", "three": "third", "five": "fifth", "eight": "eighth", "nine": "ninth", "twelve": "twelfth",
}

// pluralNumber gives "nineties" for "ninety".
func pluralNumber(words string) string {
	return lastWord(words, func(w string) string {
		if stem, ok := strings.CutSuffix(w, "y"); ok {
			return stem + "ies"
		}
		if strings.HasSuffix(w, "x") {
			return w + "es"
		}
		return w + "s"
	})
}

func lastWord(s string, change func(string) string) string {
	i := strings.LastIndexAny(s, " -") + 1
	return s[:i] + change(s[i:])
}

// atoi reads a short run of digits that is known to be valid.
func atoi(digits string) int {
	v := 0
	for i := range len(digits) {
		v = v*10 + int(digits[i]-'0')
	}
	return v
}
