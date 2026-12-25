package spoken

import (
	_ "embed"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

//go:embed data/folds.txt
var folds string // letters with accents that the model lacks, each followed by its plain form

// replaced holds characters that become another one.
var replaced = func() map[rune]rune {
	m := map[rune]rune{'￥': '¥', '￦': '₩', '٫': '.', '٬': ',', '٪': '%'}
	pairs := []rune(folds + "₀0₁1₂2₃3₄4₅5₆6₇7₈8₉9₊+₋-ₐaₑeₒoₓxₕhₖkₗlₘmₙnₚpₛsₜtᵢiⱼj")
	for i := 0; i+1 < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}
	for _, c := range "»«‹›“”„‟″‶⹂❝❞❠〝〞〟＂" {
		m[c] = '"'
	}
	for _, c := range "‘’‚‛′‵❛❜❟＇ʼʻʹ´`" {
		m[c] = '\''
	}
	for _, c := range "‐‑‒―" {
		m[c] = '-'
	}
	for _, zero := range "٠۰०０" { // Arabic, Persian, Devanagari and wide digits
		for d := range rune(10) {
			m[zero+d] = '0' + d
		}
	}
	const wide = 'Ａ' - 'A'
	for c := '!'; c <= '~'; c++ {
		if isLatin(c) || strings.ContainsRune("$%+=@/#&*-", c) {
			m[c+wide] = c
		}
	}
	return m
}()

// said holds characters that become words.
var said = func() map[rune]string {
	m := map[rune]string{
		'×': "times", '÷': "divided by", '≤': "less than or equal to", '≥': "greater than or equal to",
		'≠': "is not equal to", '≈': "approximately", '√': "square root of", '∞': "infinity", '∑': "sigma",
		'‰': "per mille", '±': "plus or minus", '=': "equals",
	}
	names := strings.Fields("alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau upsilon phi chi psi omega")
	for i, c := range []rune("αβγδεζηθικλμνξοπρστυφχψω") {
		m[c], m[unicode.ToUpper(c)] = names[i], names[i]
	}
	m['ς'] = "sigma"
	return m
}()

var raised = map[rune]rune{
	'⁰': '0', '¹': '1', '²': '2', '³': '3', '⁴': '4', '⁵': '5', '⁶': '6', '⁷': '7', '⁸': '8', '⁹': '9', '⁻': '-', '⁺': '+', 'ⁿ': 'n',
}

var areas = map[string]string{
	"m2": "square meters", "km2": "square kilometers", "cm2": "square centimeters", "mm2": "square millimeters",
	"mi2": "square miles", "m3": "cubic meters", "cm3": "cubic centimeters",
}

const (
	currencies = "$€£¥¢₹₩"
	separators = "–*—[]{}•‣◦·→←↑↓➡➜"
)

// isHidden reports the marks that switch between writing directions.
func isHidden(c rune) bool {
	return c == 0x200E || c == 0x200F || c == 0x061C || c >= 0x202A && c <= 0x202E || c >= 0x2066 && c <= 0x2069 || c == 0xFEFF
}

func isEmoji(c rune) bool {
	return c >= 0x1F000 && c <= 0x1FAFF || c >= 0x2600 && c <= 0x27BF || c >= 0x2B00 && c <= 0x2BFF || c == 0xFE0F || c == 0x200D
}

// reader goes over a text once, character by character.
type reader struct {
	in     []rune
	at     int  // the next character to read
	before rune // the one before c
	out    buffer
}

func readCharacters(text string) string {
	r := &reader{in: []rune(text), before: none}
	for r.at < len(r.in) {
		c := r.in[r.at]
		r.at++
		r.read(c)
		r.before = c
	}
	r.out.trim()
	return string(r.out.text)
}

func (r *reader) next() rune {
	if r.at < len(r.in) {
		return r.in[r.at]
	}
	return none
}

// read handles c and may also take characters behind it.
func (r *reader) read(c rune) {
	if plain, ok := replaced[c]; ok {
		r.out.put(plain)
		return
	}
	if words, ok := said[c]; ok {
		r.out.say(words)
		return
	}
	switch {
	case isHidden(c):
	case c == '★' || c == '☆':
		r.at--
		r.stars()
	case c == '°' || c == 'º' || c == '℃' || c == '℉':
		r.circle(c)
	case raised[c] != 0:
		r.power(c)
	case c == '¼' || c == '½' || c == '¾':
		r.fraction(c)
	case c == '❤' || c == '♥':
		r.out.say("love")
	case strings.ContainsRune("#<>~*–", c) && r.beforeNumber(c):
	case c == '-' && r.next() == '-':
		for r.next() == '-' {
			r.at++
		}
		r.out.space()
	case strings.ContainsRune(separators, c):
		r.out.space()
	case strings.ContainsRune(currencies, c):
		r.currency(c)
	case c == '…':
		r.out.put('.')
	case strings.ContainsRune(":;()", c):
		r.pause(c)
	case isEmoji(c) || unicode.IsControl(c) || unicode.IsSpace(c):
		r.out.space()
	default:
		r.out.put(c)
	}
}

// stars reads a rating such as ★★★☆☆ or ★★★½.
func (r *reader) stars() {
	full, empty := 0, 0
	for ; r.next() == '★' || r.next() == '☆'; r.at++ {
		if r.next() == '★' {
			full++
		} else {
			empty++
		}
	}
	count, all := strconv.Itoa(full), full+empty
	if r.next() == '½' {
		r.at++
		count, all = count+".5", all+1
	}
	if empty > 0 {
		count += " out of " + strconv.Itoa(all)
	}
	r.out.say(count + " stars")
}

// circle reads the sign of degrees, which also stands in "N°" for "number".
func (r *reader) circle(c rune) {
	switch {
	case (c == '°' || c == 'º') && r.out.endsWithN():
		word := "number"
		if r.out.last() == '.' {
			r.out.cut(1)
		}
		if r.out.last() == 'N' {
			word = "Number"
		}
		r.out.cut(1)
		r.out.say(word)
		return
	case c == 'º':
		r.out.put(c)
		return
	case r.out.endsWithOne():
		r.out.say("degree")
	default:
		r.out.say("degrees")
	}
	scale, end := "", r.at
	letter := map[rune]rune{'℃': 'C', '℉': 'F'}[c]
	if letter == 0 {
		letter, end = r.next(), r.at+1
	}
	switch letter {
	case 'C', 'م':
		scale = "Celsius"
	case 'F', 'ف':
		scale = "Fahrenheit"
	}
	if scale != "" && (end >= len(r.in) || !isPlain(r.in[end])) {
		r.at = end
		r.out.write(scale)
	}
}

// power reads the small raised digits of "x²" and "50 m²".
func (r *reader) power(c rune) {
	number := string(raised[c])
	for raised[r.next()] != 0 {
		number += string(raised[r.next()])
		r.at++
	}
	letters := r.out.tail(isLatin)
	unit := string(r.out.text[len(r.out.text)-letters:])
	switch area := areas[unit+number]; {
	case area != "" && r.out.endsWithUnit():
		r.out.cut(letters)
		r.out.write(area)
	case !isWord(r.before) && r.before != ')':
		r.out.write(number)
	case number == "2":
		r.out.say("squared")
	case number == "3":
		r.out.say("cubed")
	default:
		r.out.say("to the power of " + number)
	}
}

func (r *reader) fraction(c rune) {
	words := map[rune]string{'¼': "a quarter", '½': "a half", '¾': "three quarters"}[c]
	if isDigit(r.before) {
		words = "and " + words
	}
	r.out.say(words)
}

// beforeNumber reads signs that have a meaning before a number. It reports
// whether c was one of them.
func (r *reader) beforeNumber(c rune) bool {
	rest := r.in[r.at:]
	free := r.before == none || unicode.IsSpace(r.before)
	switch {
	case c == '#' && (startsWithNumber(rest) || startsWithCode(rest)):
		r.out.say("number")
	case c == '<' && free && isDigit(firstBehindSpaces(rest)):
		r.out.say("less than")
	case c == '>' && free && isDigit(firstBehindSpaces(rest)):
		r.out.say("greater than")
	case !isDigit(r.next()):
		return false
	case c == '~':
		r.out.say("about")
	case c == '*' && free:
		r.out.say("star")
	case c == '–' && r.out.endsWithNumber():
		r.out.put('-')
	default:
		return false
	}
	return true
}

func firstBehindSpaces(text []rune) rune {
	i := slices.IndexFunc(text, func(c rune) bool { return c != ' ' })
	if i < 0 {
		return none
	}
	return text[i]
}

// startsWithNumber reports "12 …" but not "12a", "12-3" or "12/3".
func startsWithNumber(text []rune) bool {
	n := slices.IndexFunc(text, func(c rune) bool { return !isDigit(c) })
	if n < 0 {
		return len(text) > 0
	}
	return n > 0 && !isWord(text[n]) && text[n] != '-' && text[n] != '/'
}

// startsWithCode reports a code such as "AB-12" or "12-034".
func startsWithCode(text []rune) bool {
	n := slices.IndexFunc(text, func(c rune) bool { return !isPlain(c) && c != '-' })
	if n < 0 {
		n = len(text)
	}
	code := strings.TrimRight(string(text[:n]), "-")
	return code != "" && code[0] != '-' && some(code, isDigit) && (some(code, isLatin) || strings.Contains(code, "-0"))
}

// currency closes the space in "5 $" and "$ 5".
func (r *reader) currency(c rune) {
	switch {
	case r.out.endsWithDigitAndSpace() && !isDigit(r.next()):
		r.out.trim()
	case !isLatin(r.before) && spacedAmount(r.in[r.at:]):
		r.at++
	}
	r.out.put(c)
}

// spacedAmount reports a space and a number that does not start a range.
func spacedAmount(text []rune) bool {
	if len(text) < 2 || !unicode.IsSpace(text[0]) || !isDigit(text[1]) {
		return false
	}
	n := slices.IndexFunc(text[1:], func(c rune) bool { return !isDigit(c) })
	return n < 0 || text[1+n] != '-'
}

// pause turns colons, semicolons and brackets into commas, except for the colon
// in "10:30".
func (r *reader) pause(c rune) {
	inside := func(c rune) bool { return c != none && !unicode.IsSpace(c) }
	if c == ':' && inside(r.before) && inside(r.next()) {
		r.out.put(c)
		return
	}
	r.out.trim()
	r.out.put(',')
	r.out.space()
}
