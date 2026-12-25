package spoken

import (
	_ "embed"
	"slices"
	"strings"
	"unicode"
)

//go:embed data/tlds.txt
var tldList string // ends of internet addresses, from IANA

var tlds = func() map[string]bool {
	m := map[string]bool{}
	for _, t := range strings.Fields(tldList) {
		m[t] = true
	}
	return m
}()

// dashedDigits reads "4111-1111-1111" and "12_34", but leaves dates alone. Long
// groups are read digit by digit.
func dashedDigits(word string) (string, bool) {
	body, end := cutMarks(word)
	isDash := func(c rune) bool { return c == '-' || c == '_' }
	if !all(body, func(c rune) bool { return isDigit(c) || isDash(c) }) || strings.Count(body, "-")+strings.Count(body, "_") < 2 {
		return "", false
	}
	groups := strings.FieldsFunc(body, isDash)
	if len(strings.Split(strings.ReplaceAll(body, "_", "-"), "-")) != len(groups) || looksLikeDate(body) {
		return "", false
	}
	var out []string
	at := 0
	for _, g := range groups {
		if len(g) >= 4 {
			out = append(out, strings.Split(g, "")...)
		} else {
			out = append(out, g)
		}
		at += len(g)
		if at < len(body) && body[at] == '_' {
			out = append(out, "underscore")
		}
		at++
	}
	return strings.Join(out, " ") + end, true
}

func looksLikeDate(body string) bool {
	p := strings.Split(body, "-")
	if len(p) != 3 {
		return false
	}
	dayAndMonth := func(a, b string) bool {
		x, ok1 := twoDigits(a)
		y, ok2 := twoDigits(b)
		return ok1 && ok2 && x >= 1 && y >= 1 && (x <= 31 && y <= 12 || x <= 12 && y <= 31)
	}
	return len(p[0]) == 4 && dayAndMonth(p[1], p[2]) || (len(p[2]) == 4 || len(p[2]) == 2) && dayAndMonth(p[0], p[1])
}

// codeLetters takes the letters of "ISO-9001" apart, but not those of words such
// as "COVID-19".
func codeLetters(word string) (string, bool) {
	body, end := cutMarks(word)
	parts := strings.Split(body, "-")
	if len(parts) < 2 || !all(parts[0], isDigitOrCapital) || !some(body, isDigit) {
		return "", false
	}
	if slices.ContainsFunc(parts[1:], func(p string) bool { return p == "" || !all(p, isPlain) }) {
		return "", false
	}
	for i, p := range parts {
		if all(p, isUpper) && (len(p) == 2 || len(p) == 3 || len(p) == 4 && !strings.ContainsAny(p, "AEIOU")) {
			parts[i] = strings.Join(strings.Split(p, ""), " ")
		}
	}
	said := strings.Join(parts, "-")
	return said + end, said != body
}

// labels reads the parts of a host name, which are divided by dots.
func labels(s string, is func(rune) bool) (parts []string, rest string) {
	part, rest := leading(s, is)
	if part == "" {
		return nil, s
	}
	parts = []string{part}
	for strings.HasPrefix(rest, ".") {
		part, after := leading(rest[1:], is)
		if part == "" {
			break
		}
		parts, rest = append(parts, part), after
	}
	return parts, rest
}

// name puts the names of signs between the words they divide.
func name(s string, names map[rune]string) []string {
	var out []string
	from := 0
	for i, c := range s {
		if n := names[c]; n != "" {
			if from < i {
				out = append(out, s[from:i])
			}
			out = append(out, n)
			from = i + 1
		}
	}
	if from < len(s) {
		out = append(out, s[from:])
	}
	return out
}

// spellShort has the ends of addresses spelled, such as "io".
func spellShort(s string) string {
	switch {
	case s == "www" || s == "WWW":
		return "W-W-W"
	case len(s) == 2 && s[0] < 0x80 && s[1] < 0x80:
		return strings.ToUpper(s[:1] + "-" + s[1:])
	}
	return s
}

func email(word string) (string, bool) {
	user, rest, _ := strings.Cut(word, "@")
	if user == "" || !all(user, func(c rune) bool { return isPlain(c) || strings.ContainsRune("-_.+", c) }) {
		return "", false
	}
	host, end := labels(rest, func(c rune) bool { return isPlain(c) || c == '-' })
	if len(host) < 2 || !all(end, isMark) {
		return "", false
	}
	out := append(name(user, map[rune]string{'-': "dash", '.': "dot", '+': "plus", '_': "underscore"}), "at")
	for _, l := range host[:len(host)-1] {
		out = append(append(out, name(l, map[rune]string{'-': "dash"})...), "dot")
	}
	return strings.Join(out, " ") + " " + spellShort(host[len(host)-1]) + end, true
}

var addressNames = map[rune]string{
	'-': "dash", '/': "slash",
	'0': "0", '1': "1", '2': "2", '3': "3", '4': "4", '5': "5", '6': "6", '7': "7", '8': "8", '9': "9",
}

// address reads "https://www.example.com/docs" and "example.io".
func address(word string) (string, bool) {
	var out []string
	rest, hasScheme := strings.CutPrefix(word, "https://")
	if hasScheme {
		out = append(out, "H-T-T-P-S colon slash slash")
	} else if rest, hasScheme = strings.CutPrefix(word, "http://"); hasScheme {
		out = append(out, "H-T-T-P colon slash slash")
	}
	host, rest := labels(rest, func(c rune) bool { return isWord(c) || c == '-' })
	path, end := leading(rest, func(c rune) bool { return isWord(c) || c == '-' || c == '/' })
	if len(host) < 2 || !all(end, isMark) || !isInternet(host, hasScheme) {
		return "", false
	}
	add := func(part string) {
		for _, w := range name(part, addressNames) {
			out = append(out, spellShort(w))
		}
	}
	for i, l := range host {
		if i > 0 {
			out = append(out, "dot")
		}
		add(l)
	}
	add(path)
	return strings.Join(out, " ") + end, true
}

// isInternet tells an address from two sentences without a space between them,
// such as "home.He".
func isInternet(host []string, hasScheme bool) bool {
	end := host[len(host)-1]
	mixed := some(end, unicode.IsUpper) && some(end, unicode.IsLower)
	return tlds[strings.ToUpper(end)] && (!mixed || hasScheme || strings.EqualFold(host[0], "www"))
}
