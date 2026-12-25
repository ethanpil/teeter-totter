package spoken

import (
	"slices"
	"strings"
)

// A phraseRule looks at the words from here on. It returns what is said instead
// of the first used of them; 0 means that the rule does not fit. before is what
// was written last, or "" at the start.
type phraseRule func(before string, words []string) (said string, used int)

// A wordRule looks at one word alone. ok is false when it does not fit.
type wordRule func(word string) (said string, ok bool)

// The first rule that fits is used, so the order matters.
var (
	phraseRules = []phraseRule{
		areaUnit, unit, largeAmount, digitGroups, cardEnding, lieutenantColonel, shortInContext,
		hourBeforeNoon, clock, dayRange,
	}
	wordRules = []wordRule{
		number, amount, dashedDigits, codeLetters, email, address, shortWord, stretched, date,
	}
)

func readWords(text string) string {
	var out []string
	before := ""
	for words := strings.Split(text, " "); len(words) > 0; {
		said, used := readPhrase(before, words)
		if used == 0 {
			var ok bool
			if said, ok = readWord(words[0]); !ok {
				said = readSymbols(words[0])
			}
			used = 1
		}
		out = append(out, said)
		before, words = said, words[used:]
	}
	return strings.Join(out, " ")
}

func readPhrase(before string, words []string) (said string, used int) {
	for _, rule := range phraseRules {
		if said, used = rule(before, words); used > 0 {
			return said, used
		}
	}
	return "", 0
}

func readWord(word string) (string, bool) {
	for _, rule := range wordRules {
		if said, ok := rule(word); ok {
			return said, true
		}
	}
	return "", false
}

// readAgain applies the rules for single words to the result of another rule.
func readAgain(text string) string {
	words := strings.Split(text, " ")
	for i, w := range words {
		if said, ok := readWord(w); ok {
			words[i] = said
		}
	}
	return strings.Join(words, " ")
}

var slashUnits = strings.Fields("km kg mg ml mL dL mol kJ kW kWh Hz min hr hrs sec ft lb lbs oz mi mph kph yd cm mm yr wk mo kcal rpm")

// readSymbols takes "and/or" apart, except for units such as "km/hr", and names
// the signs @ and +.
func readSymbols(word string) string {
	body := strings.TrimRightFunc(word, func(c rune) bool { return isSymbol(c) && c != '/' })
	parts := strings.Split(body, "/")
	isWordOfItsOwn := func(p string) bool {
		return len([]rune(p)) >= 2 && all(p, isLetter) && !slices.Contains(slashUnits, p)
	}
	if len(parts) > 1 && !slices.ContainsFunc(parts, func(p string) bool { return !isWordOfItsOwn(p) }) {
		return readAgain(strings.Join(parts, " ") + word[len(body):])
	}
	if !strings.ContainsAny(word, "@+") {
		return word
	}
	var out buffer
	for _, c := range word {
		switch c {
		case '@':
			out.say("at")
		case '+':
			out.say("plus")
		default:
			out.put(c)
		}
	}
	out.trim()
	return readAgain(string(out.text))
}
