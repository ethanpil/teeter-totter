package spoken

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// currencyNames have the form for one and the one for more.
var currencyNames = map[rune][2]string{
	'$': {"dollar", "dollars"}, '€': {"euro", "euros"}, '£': {"pound", "pounds"}, '¥': {"yen", "yen"},
	'¢': {"cent", "cents"}, '₹': {"rupee", "rupees"}, '₩': {"won", "won"},
}

// cutCurrency divides "$5" and "5$" into the sign and the number.
func cutCurrency(word string) (sign rune, rest string, ok bool) {
	sign = first(word)
	if _, ok := currencyNames[sign]; ok {
		return sign, word[utf8.RuneLen(sign):], true
	}
	sign = last(word)
	if _, ok := currencyNames[sign]; ok {
		return sign, word[:len(word)-utf8.RuneLen(sign)], true
	}
	return 0, "", false
}

// scales are what can follow an amount. Longer ones come before their own ends.
var scales = [][2]string{
	{"thousand", "thousand"}, {"million", "million"}, {"billion", "billion"}, {"trillion", "trillion"},
	{"bn", "billion"}, {"BN", "billion"}, {"mn", "million"}, {"tn", "trillion"}, {"k", "thousand"}, {"K", "thousand"},
	{"m", "million"}, {"M", "million"}, {"b", "billion"}, {"B", "billion"},
}

// amount reads "$4.59", "€2bn" and "5¢".
func amount(word string) (string, bool) {
	body, end := cutMarks(word)
	if after, ok := strings.CutPrefix(body, "-"); ok {
		if sign := first(after); currencyNames[sign][0] != "" { // -$5
			n := utf8.RuneLen(sign)
			body = after[:n] + "-" + after[n:]
		}
	}
	sign, value, ok := cutCurrency(body)
	if !ok {
		return "", false
	}
	for _, s := range scales {
		if n, ok := strings.CutSuffix(value, s[0]); ok && isDigit(last(n)) {
			said, ok := scaled(n, s[1], sign)
			return said + end, ok
		}
	}
	if said, ok := withCents(value, sign); ok {
		return said + end, true
	}
	said, _, ok := quantity(value)
	name := currencyNames[sign][1]
	if sign == '¢' && value == "1" {
		name = "cent"
	}
	return said + " " + name + end, ok
}

func scaled(value, scale string, sign rune) (string, bool) {
	said, end, ok := quantity(value)
	return said + " " + scale + " " + currencyNames[sign][1], ok && end == ""
}

// withCents reads an amount with exactly two decimals.
func withCents(value string, sign rune) (string, bool) {
	whole, cents, ok := strings.Cut(value, ".")
	if !ok || sign == '¢' || len(cents) != 2 || !isNumber(cents) || !hasGoodCommas(whole) {
		return "", false
	}
	said, _, ok := quantity(whole)
	if !ok {
		return "", false
	}
	names := currencyNames[sign]
	units := said + " " + names[1]
	if whole == "1" {
		units = said + " " + names[0]
	}
	if cents == "00" {
		return units, true
	}
	cents = strings.TrimPrefix(cents, "0") + " cents"
	if said == "0" {
		return cents, true
	}
	return units + " and " + cents, true
}

// hasGoodCommas reports "123" and "1,234", but not "1234" and "12,34".
func hasGoodCommas(whole string) bool {
	groups := strings.Split(whole, ",")
	for i, g := range groups {
		if !isNumber(g) || len(g) > 3 || i > 0 && len(g) != 3 {
			return false
		}
	}
	return true
}

// largeAmount reads "$3.5 billion".
func largeAmount(_ string, words []string) (string, int) {
	if len(words) < 2 {
		return "", 0
	}
	scale, end := cutMarks(words[1])
	sign, value, ok := cutCurrency(words[0])
	if !ok || !slices.Contains([]string{"thousand", "million", "billion", "trillion"}, scale) {
		return "", 0
	}
	said, ok := scaled(value, scale, sign)
	if !ok {
		return "", 0
	}
	return said + end, 2
}
