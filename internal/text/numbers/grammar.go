package numbers

import (
	"regexp"
	"strings"
)

// form is the shape a number takes from what it counts. Languages that do not
// tell some of them apart treat them alike.
type form int

const (
	counting  form = iota // alone: "eins", "uno"
	masculine             // before a noun: "ein", "un"
	feminine              // "eine", "una"
)

// grammar is everything that is special about one language.
type grammar struct {
	// cardinal writes numbers below limit.
	cardinal func(n int, f form) string
	// ordinal writes numbers below 1000. suffix is what stood after the digits, in
	// German with the noun, and before is the word in front of them.
	ordinal func(n int, suffix, before string) string
	// year writes a number of four digits from 1100 to 1999 that may be a year.
	year func(n int) string
	// clock writes a time of day.
	clock func(hour, minute int) string
	// date puts the words of a date together.
	date func(day int, month, year, before string) string
	// noun tells the form that a number takes before a word.
	noun func(word string) form
	// decimal writes the digits after the comma.
	decimal func(g *grammar, digits string) string

	comma, dot, minus, to, ratio, over string // the words for , . - – : and /
	per                                string // the / in "km/h"
	score                              string // the - in "3-0", or ""
	versus                             string // the x in "3x1" when it is a score, or ""
	percent, permille                  string

	months     []string
	firstOfMay bool   // the first day of a month is an ordinal
	dayMonth   string // what stands between day and month: " " or " de "
	dateWords  string // words before a date such as 25/12

	ordinalMark *regexp.Regexp // after the digits, or nil
	smallWords  string         // words that follow degrees, as opposed to nouns: "30° all'ombra"
	singular    string         // articles that go with an ordinal: "il 5°"
	hourMark    *regexp.Regexp // after a time such as 14:30
	clockWords  string         // words before a time such as 14.30
	oneOClock   string         // words that make 1 a time of day: "a la 1"
	hours       *regexp.Regexp // 14h30, or nil

	currencies   map[string]currency
	cents        string          // between euros and cents: " " or " y "
	nameCents    bool            // say the word for cents after euros too
	scales       map[string]unit // words such as "Mio." after an amount; one letter needs a currency behind it
	scaleOf      string          // "de" in "tres millones de euros"
	units        map[string]unit
	halves       map[string]string // words for 1/2, 2/3 and so on
	partWords    string            // words that follow a fraction and not a date
	labels       string            // words that a number names, not counts: "Satz 1"
	phones       *regexp.Regexp    // phone numbers that do not start with 0 or +, or nil
	shortForms   map[string]string // "Nr." before a number
	signs        map[rune]string
	halfFeminine string         // 1/2 before a feminine noun, when it differs
	bareEnding   *regexp.Regexp // letters that join a number, such as "er" in 90er; % stands for its word
}

type unit struct {
	one, many string
	form      form
}

type currency struct {
	unit
	centOne, centMany string
}

func (u unit) name(single bool) string {
	if single {
		return u.one
	}
	return u.many
}

// units reads a table with lines of the form "sign|one|many", and "|f" after a
// feminine word. Degrees may be written "° C" and with the ordinal mark.
func units(table string) map[string]unit {
	out := map[string]unit{}
	for line := range strings.Lines(table) {
		if f := strings.Split(strings.TrimSpace(line), "|"); len(f) >= 3 {
			for _, sign := range []string{f[0], strings.Replace(f[0], "°", "° ", 1)} {
				out[strings.TrimSpace(sign)] = newUnit(f[1:])
				out[strings.TrimSpace(strings.Replace(sign, "°", "º", 1))] = newUnit(f[1:])
			}
		}
	}
	return out
}

func newUnit(f []string) unit {
	u := unit{one: f[0], many: f[1], form: masculine}
	if f[len(f)-1] == "f" {
		u.form = feminine
	}
	return u
}

// currencies reads lines of the form "sign|one|many|cent|cents", and "|f" when
// the first word is feminine. A currency without small change has "-" there. The
// names count as signs too: "5,50 euros".
func currencies(table string) map[string]currency {
	out := map[string]currency{}
	for line := range strings.Lines(table) {
		f := strings.Split(strings.TrimSpace(line), "|")
		if len(f) < 5 {
			continue
		}
		c := currency{unit: newUnit(f[1:])}
		if f[3] != "-" {
			c.centOne, c.centMany = f[3], f[4]
		}
		out[f[0]], out[c.one], out[c.many] = c, c, c
	}
	for code, sign := range map[string]string{"EUR": "€", "USD": "$", "US$": "$", "GBP": "£", "JPY": "¥", "BRL": "R$"} {
		out[code] = out[sign]
	}
	return out
}

// pairs reads a table of the form "a=b, c=d".
func pairs(table string) map[string]string {
	out := map[string]string{}
	for entry := range strings.SplitSeq(table, ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(entry), "=")
		out[key] = value
	}
	return out
}

// has reports whether a word is in a list with spaces between the words.
func has(list, word string) bool {
	return word != "" && strings.Contains(" "+list+" ", " "+strings.ToLower(word)+" ")
}

func hasSuffix(word string, endings ...string) bool {
	for _, e := range endings {
		if strings.HasSuffix(word, e) {
			return true
		}
	}
	return false
}

// limit is the first number without a name in the tables.
const limit = 1_000_000_000_000_000

// digits writes a number digit by digit.
func (g *grammar) digits(s string) string {
	words := make([]string, len(s))
	for i := range len(s) {
		words[i] = g.cardinal(int(s[i]-'0'), counting)
	}
	return strings.Join(words, " ")
}

// pairDecimals says up to two digits after the comma as a number, "vierzehn",
// and more of them one by one.
func pairDecimals(g *grammar, digits string) string {
	if len(digits) > 2 {
		return g.digits(digits)
	}
	return g.code(digits)
}

func singleDecimals(g *grammar, digits string) string { return g.digits(digits) }

// code reads digits that may begin with zeros: "05" is "zero five".
func (g *grammar) code(digits string) string {
	rest := strings.TrimLeft(digits, "0")
	zeros := g.digits(digits[:len(digits)-len(rest)])
	switch {
	case rest == "":
		return zeros
	case len(rest) > 15:
		return g.digits(digits)
	case zeros == "":
		return g.cardinal(atoi(rest), counting)
	}
	return zeros + " " + g.cardinal(atoi(rest), counting)
}

func atoi(digits string) int {
	n := 0
	for i := range len(digits) {
		n = 10*n + int(digits[i]-'0')
	}
	return n
}
