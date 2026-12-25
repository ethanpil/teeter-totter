package numbers

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// amount is a number as it stands in the text.
type amount struct {
	whole, frac string // digits before and after the comma
	grouped     bool   // it had marks between the thousands
	dot         bool   // it had a dot for the comma
	end         int
}

func (n amount) single() bool { return n.frac == "" && atoiShort(n.whole) == 1 }

func atoiShort(digits string) int {
	if len(digits) > 15 {
		return -1
	}
	return atoi(digits)
}

func (t *speller) digitsEnd(j int) int {
	for isDigit(t.at(j)) {
		j++
	}
	return j
}

func (t *speller) scan(i int) amount {
	n := amount{end: t.digitsEnd(i)}
	n.whole = t.s[i:n.end]
	if len(n.whole) <= 3 && n.whole[0] != '0' {
		t.scanGroups(&n)
	}
	mark := t.at(n.end)
	fracEnd := t.digitsEnd(n.end + 1)
	list := t.at(fracEnd) == mark && isDigit(t.at(fracEnd+1)) // 1,2,3 or 1.2.3
	if fracEnd > n.end+1 && !list && (mark == ',' || mark == '.') {
		n.frac, n.dot = t.s[n.end+1:fracEnd], mark == '.'
		n.end = fracEnd
	}
	for _, none := range []string{",-", ",–"} { // no cents
		if strings.HasPrefix(t.from(n.end), none) {
			n.end += len(none)
		}
	}
	return n
}

// scanGroups reads 1.234.567, 1 234 567 and 1'234'567. With commas there must be
// two groups at least, or a dot as in 1,234.50, because 1,234 is a decimal number.
func (t *speller) scanGroups(n *amount) {
	for _, mark := range []string{".", " ", "'", "’", ","} {
		groups, end, digits := 0, n.end, n.whole
		for strings.HasPrefix(t.from(end), mark) && t.digitsEnd(end+len(mark)) == end+len(mark)+3 {
			digits += t.s[end+len(mark) : end+len(mark)+3]
			end += len(mark) + 3
			groups++
		}
		if groups == 1 && mark == "," && t.at(end) == '.' && isDigit(t.at(end+1)) {
			groups++
		}
		goesOn := strings.HasPrefix(t.from(end), mark) && isDigit(t.at(end+len(mark))) // 192.168.0.1
		if (groups > 1 || groups == 1 && mark != ",") && (mark == " " || !goesOn) {
			n.whole, n.end, n.grouped = digits, end, true
			return
		}
	}
}

const longestPlain = 9 // more digits than this without marks are a code

// words reads an amount.
func (t *speller) words(n amount, f form) string {
	code := len(n.whole) > 1 && n.whole[0] == '0' || len(n.whole) > longestPlain && !n.grouped || len(n.whole) > 15
	switch {
	case n.frac != "":
		f = counting
	case code:
		return t.g.digits(n.whole)
	}
	if code {
		return t.g.digits(n.whole) + " " + t.g.comma + " " + t.g.digits(n.frac)
	}
	words := t.g.cardinal(atoi(n.whole), f)
	if t.g.year != nil && !n.grouped && isYear(n.whole) && strings.HasSuffix(n.whole, "00") { // fünfzehnhundert Euro
		words = t.g.year(atoi(n.whole))
	}
	switch {
	case n.frac == "":
		return words
	case n.dot: // version 3.12
		return words + " " + t.g.dot + " " + pairDecimals(t.g, n.frac)
	}
	return words + " " + t.g.comma + " " + t.g.decimal(t.g, n.frac)
}

// yearWords reads a year, written with two or four digits.
func (t *speller) yearWords(digits string) string {
	if y := atoi(digits); t.g.year != nil && isYear(digits) {
		return t.g.year(y)
	}
	return t.g.code(digits)
}

// isRecent reports whether digits are a year from 1800 to 2099.
func isRecent(digits string) bool { return len(digits) == 4 && digits >= "1800" && digits <= "2099" }

func isYear(digits string) bool { return len(digits) == 4 && digits >= "1100" && digits <= "1999" }

// number reads an amount together with the sign, unit or ending behind it.
func (t *speller) number() bool {
	n := t.scan(t.i)
	if t.ratio(n) || t.chain(n) || t.ordinal(n) || t.times(n) || t.metres(n) {
		return true
	}
	if e := t.g.bareEnding; e != nil && n.frac == "" { // 90er, 100%ig
		if ending := e.FindString(t.from(n.end)); ending != "" && t.ends(n.end+len(ending)) {
			t.say(t.plainNumber(n)+strings.Replace(ending, "%", strings.ToLower(t.g.percent), 1), n.end+len(ending))
			return true
		}
	}
	if t.amountOf(n) || t.measure(n) {
		return true
	}
	n.dot = n.dot && !t.counts(n.end) // 3.5 Prozent
	words := t.plainNumber(n)
	if words == "una" && t.g == italian && startsWithVowel(t.wordAfter(n.end)) {
		t.say("un'", n.end+1)
		return true
	}
	t.say(words, n.end)
	t.read = n
	return true
}

// counts is amountFollows for a number that may begin a range: "4.50 bis 6.50 €".
func (t *speller) counts(j int) bool {
	if t.amountFollows(j) {
		return true
	}
	next := j + len(timeRange.FindString(t.from(j)))
	return next > j && isDigit(t.at(next)) && t.amountFollows(t.scan(next).end)
}

func startsWithVowel(word string) bool {
	return word != "" && strings.ContainsRune("aeiou", rune(word[0]))
}

func (t *speller) plainNumber(n amount) string {
	if n.frac == "" && !n.grouped && isYear(n.whole) {
		return t.yearWords(n.whole)
	}
	at := n.end
	if m := mixedFraction.FindString(t.from(at)); m != "" { // 1 1/2 tazas
		at += len(m)
	}
	f := counting
	if word := t.wordAfter(at); word != "" {
		f = t.g.noun(word)
	}
	switch {
	case t.g == german && at > n.end: // ein einhalb
		f = masculine
	case t.labelled > 0 && t.i-t.labelled <= 1, has(t.g.labels, t.wordBeforeAny(" .")): // Satz 1 BGB
		f = counting
	case f == counting && n.single() && has(t.g.oneOClock, t.wordBefore()):
		f = feminine
	}
	return t.words(n, f)
}

var mixedFraction = regexp.MustCompile(`^ \d/\d\b`)

// amountFollows reports whether the number that ends at j has a sign, unit or
// scale behind it, or the name of one.
func (t *speller) amountFollows(j int) bool {
	if t.at(j) == ' ' {
		j++
	}
	rest := t.from(j)
	if strings.HasPrefix(rest, "%") || strings.HasPrefix(rest, "‰") || longest(t.g.currencies, rest) != "" || longest(t.g.scales, rest) != "" || longest(t.g.units, rest) != "" {
		return true
	}
	names := []string{t.g.percent, t.g.permille}
	for _, u := range t.g.units {
		names = append(names, u.one, u.many)
	}
	return slices.ContainsFunc(names, func(name string) bool {
		return strings.HasPrefix(rest, name) && t.ends(j+len(name))
	})
}

// ratio reads 3:2.
func (t *speller) ratio(n amount) bool {
	if n.frac != "" || t.at(n.end) != ':' || !isDigit(t.at(n.end+1)) {
		return false
	}
	t.say(t.words(n, counting)+" "+t.g.ratio+" ", n.end+1)
	return true
}

// chain reads version numbers and addresses such as 192.168.0.1, and lists such
// as 1,2,3.
func (t *speller) chain(n amount) bool {
	mark := t.at(n.end)
	if n.frac != "" || n.grouped || mark != '.' && mark != ',' || !isDigit(t.at(n.end+1)) {
		return false
	}
	between := ", "
	if mark == '.' {
		between = " " + t.g.dot + " "
	}
	words, end := []string{t.g.code(n.whole)}, n.end
	for t.at(end) == mark && isDigit(t.at(end+1)) {
		next := t.digitsEnd(end + 1)
		words = append(words, t.g.code(t.s[end+1:next]))
		end = next
	}
	t.say(strings.Join(words, between), end)
	return true
}

func (t *speller) ordinal(n amount) bool {
	if n.frac != "" || len(n.whole) > 3 {
		return false
	}
	suffix := ""
	switch {
	case t.g == german:
		if !t.germanOrdinal(n.end) {
			return false
		}
		suffix = "."
	case t.g.ordinalMark == nil:
		return false
	default:
		suffix = t.g.ordinalMark.FindString(t.from(n.end))
		if suffix == "" || !t.ends(n.end+len(suffix)) || t.degrees(n, suffix) {
			return false
		}
		if next := t.wordAfter(n.end + len(suffix)); (t.g == italian || t.g == spanish) && (suffix == "a" || suffix == "o") &&
			(next == "" || has(t.g.smallWords, next)) { // Via Roma 1a
			return false
		}
	}
	t.sayOrdinal(atoi(n.whole), suffix, n.end+len(suffix))
	return true
}

// agree finds the word that decides the ending of an ordinal. After "and" or a dash,
// and in a list, it is the one of the ordinal before: "am 5. und 6. Juni".
func (t *speller) agree() {
	before, s := t.wordBefore(), t.s[:t.i]
	joined := has("und oder bis", before) || hasSuffix(s, "-", "–", "/") || t.i == t.ordered+len(", ")
	if !joined || t.ordered == 0 || t.i-t.ordered > len(" oder ") {
		t.article = before
	}
}

// sayOrdinal reads an ordinal.
func (t *speller) sayOrdinal(n int, suffix string, end int) {
	t.agree()
	switch next := t.wordAfter(end); {
	case t.g == german: // the noun decides the ending
		suffix += t.countedAfter(end)
	case t.g == spanish && strings.ContainsAny(suffix, "º°") && (n%10 == 1 || n%10 == 3) && n != 11 &&
		next != "" && !has(t.g.smallWords, next): // el tercer piso
		suffix = "er"
	}
	t.say(t.g.ordinal(n, suffix, t.article), end)
	t.ordered = end
}

// germanOrdinal tells the ordinal in "der 3. Platz" from a number at the end of
// a sentence.
func (t *speller) germanOrdinal(end int) bool {
	next, _ := utf8.DecodeRuneInString(strings.TrimPrefix(t.from(end), ". "))
	before := t.wordBefore()
	return strings.HasPrefix(t.from(end), ". ") && unicode.IsLetter(next) &&
		(has(germanArticles, before) || has(germanPrepositions, before) || has(germanOwners, before) ||
			has(germanCounted, t.countedAfter(end+1)))
}

// countedAfter finds the noun of a German ordinal that ends at j, also in "3. und
// 4. Klasse".
func (t *speller) countedAfter(j int) string {
	if m := nextDay.FindStringSubmatch(t.from(j)); m != nil && m[1] != "" {
		j += len(m[0])
	}
	return t.wordAfter(j)
}

// secondMark finds the other mark in "1° e 2° posto".
var secondMark = regexp.MustCompile(`^[°º] (?:e|y|o|a|al) (\d{1,3})([°º])`)

// degrees tells "20° C" and "30° all'ombra" from the ordinal in "3° posto". Many
// people write the ordinal mark for degrees and the other way round.
func (t *speller) degrees(n amount, suffix string) bool {
	if suffix != "°" && suffix != "º" {
		return false
	}
	end, value := n.end, atoi(n.whole)
	if len(longest(t.g.units, t.from(end))) > len(suffix) { // °C
		return true
	}
	if m := secondMark.FindStringSubmatch(t.from(end)); m != nil {
		end, value = end+len(m[0])-len(m[2]), max(value, atoi(m[1]))
	}
	before, next := t.wordBefore(), t.wordAfter(end+len(suffix))
	low := value <= 10 // the usual range of ordinals
	switch {
	case value == 1:
		return t.at(t.i-1) == '-'
	case len(next) == 1 && strings.Contains("NSEW", next): // 45° N
		return true
	case has(t.g.singular, before), has(t.g.labels, t.wordBeforeAny(" .")):
		return false
	case next != "" && !has(t.g.smallWords, next):
		return !low && before == "a" // a 180° ventilato
	}
	return !low || suffix == "°" && !has("de di", next)
}

// times reads the x in "3 x 4" and "10x20 cm".
func (t *speller) times(n amount) bool {
	rest := strings.TrimPrefix(t.from(n.end), " ")
	next, ok := strings.CutPrefix(rest, "x")
	next = strings.TrimPrefix(next, " ")
	if !ok || !isDigit(firstByte(next)) || n.whole == "0" && next[0] != '0' {
		return false
	}
	end := len(t.s) - len(next)
	x, f := t.g.signs['×'], counting
	if u := t.g.units["x"]; u.many == x && len(n.whole) < 3 {
		f = u.form
	}
	if right := t.scan(end); t.g.versus != "" && len(n.whole) == 1 && len(right.whole) == 1 &&
		!t.amountFollows(right.end) && !strings.HasPrefix(strings.TrimPrefix(t.from(right.end), " "), "=") {
		x, f, t.labelled = t.g.versus, counting, end // the result of a match
	}
	t.say(t.words(n, f)+" "+x+" ", end)
	return true
}

var metresPattern = regexp.MustCompile(`^m\d\d`)

// metres reads the height 1m85.
func (t *speller) metres(n amount) bool {
	if len(n.whole) != 1 || n.frac != "" || !metresPattern.MatchString(t.from(n.end)) || !t.ends(n.end+3) {
		return false
	}
	u := t.g.units["m"]
	t.say(t.words(n, u.form)+" "+u.name(n.single())+" "+t.g.code(t.s[n.end+1:n.end+3]), n.end+3)
	return true
}

// measure reads percentages, degrees and units.
func (t *speller) measure(n amount) bool {
	n.dot = false
	end := n.end
	if t.at(end) == ' ' {
		end++
	}
	rest := t.from(end)
	for sign, words := range map[string]string{"%": t.g.percent, "‰": t.g.permille} {
		if strings.HasPrefix(rest, sign) {
			f := counting
			if t.g == german { // ein Prozent
				f = masculine
			}
			t.say(t.words(n, f)+" "+words, end+len(sign))
			return true
		}
	}
	key := longest(t.g.units, rest)
	if key == "" || key == "s" && end == n.end { // iPhone 6s
		return false
	}
	u := t.g.units[key]
	t.say(t.words(n, u.form)+" "+u.name(n.single()), t.keyEnd(key, end))
	if first, _ := utf8.DecodeRuneInString(key); unicode.IsLetter(first) { // not in 200 °C/Umluft
		t.read, t.measured = amount{whole: n.whole}, t.i
	}
	return true
}

// keyEnd finds the end of an abbreviation at j. The dot of "30 min. de" belongs
// to it, but not the one at the end of a text.
func (t *speller) keyEnd(key string, j int) int {
	end := j + len(key)
	rest := t.from(end)
	last, _ := utf8.DecodeLastRuneInString(key)
	if last == '.' && (rest == "" || rest[0] == '\n') {
		return end - 1
	}
	if after, ok := strings.CutPrefix(rest, "."); ok && unicode.IsLetter(last) && after != "" {
		next, _ := utf8.DecodeRuneInString(strings.TrimPrefix(after, " "))
		if unicode.IsLower(next) || strings.IndexByte(",;)", after[0]) >= 0 || after[0] == ' ' && longest(t.g.currencies, after[1:]) != "" {
			end++
		}
	}
	return end
}

// ---- money -----------------------------------------------------------------

// money reads "€ 5,50" when it stands at the sign.
func (t *speller) money() bool {
	if before, _ := utf8.DecodeLastRuneInString(t.s[:t.i]); isWord(before) {
		return false
	}
	sign := longest(t.g.currencies, t.s[t.i:])
	c := t.g.currencies[sign]
	if sign == "" || sign == c.one || sign == c.many {
		return false
	}
	at := t.i + len(sign)
	if t.at(at) == ' ' {
		at++
	}
	if !isDigit(t.at(at)) {
		t.say(c.many, t.i+len(sign))
		return true
	}
	n := t.scan(at)
	first := ""
	if t.at(n.end) == '-' && isDigit(t.at(n.end+1)) { // € 5-10
		first = t.words(n, c.form) + " " + t.g.to + " "
		n = t.scan(n.end + 1)
	}
	scale, end := t.scaleAfter(n.end)
	t.say(first+t.price(n, scale, c), end)
	t.measured = end
	return true
}

// amountOf reads "5,50 €" and "3 millions".
func (t *speller) amountOf(n amount) bool {
	n.dot = false
	scale, scaleEnd := t.scaleAfter(n.end)
	end := scaleEnd
	if t.at(end) == ' ' {
		end++
	}
	sign := longest(t.g.currencies, t.from(end))
	switch {
	case sign != "":
		t.say(t.price(n, scale, t.g.currencies[sign]), end+len(sign))
		t.measured = t.i
		return true
	case scale.many == "":
		return false
	}
	t.say(t.scaled(n, scale, t.g.noun(t.wordAfter(scaleEnd))), scaleEnd) // 2,5 Mrd. Menschen
	return true
}

// scaleAfter finds a word such as "millions" at j. One letter is a scale only with
// a currency behind it, because 3M is a name.
func (t *speller) scaleAfter(j int) (scale unit, end int) {
	at := j
	if t.at(at) == ' ' {
		at++
	}
	key := longest(t.g.scales, t.from(at))
	if key == "" || len(key) == 1 && longest(t.g.currencies, strings.TrimPrefix(t.from(at+1), " ")) == "" {
		return unit{}, j
	}
	return t.g.scales[key], t.keyEnd(key, at)
}

// scaled writes "tres millones". A thousand takes the form of what it counts:
// "doscientas mil personas".
func (t *speller) scaled(n amount, scale unit, noun form) string {
	f := scale.form
	if scale.many == "mil" && noun == feminine {
		f = feminine
	}
	return t.words(n, f) + " " + scale.name(n.single())
}

func (t *speller) price(n amount, scale unit, c currency) string {
	if len(n.frac) == 3 && !n.dot && !n.grouped && c == t.g.currencies["$"] { // $1,200
		n.whole, n.frac = n.whole+n.frac, ""
	}
	n.dot = false
	if scale.many != "" {
		return t.scaled(n, scale, c.form) + " " + t.g.of(scale.many, c.many) + c.many
	}
	if len(n.frac) != 2 || c.centMany == "" {
		return t.words(n, c.form) + " " + t.g.many(n, c.unit)
	}
	cents := atoi(n.frac)
	small := func(int) string { return t.g.cardinal(cents, masculine) + " " + c.cent(cents) }
	n.frac = ""
	switch whole := t.words(n, c.form) + " " + t.g.many(n, c.unit); {
	case cents == 0:
		return whole
	case atoiShort(n.whole) == 0:
		return small(cents)
	case t.g.nameCents:
		return whole + t.g.cents + small(cents)
	default:
		return whole + t.g.cents + t.g.cardinal(cents, counting)
	}
}

func (c currency) cent(n int) string {
	if n == 1 {
		return c.centOne
	}
	return c.centMany
}

// many names a currency behind an amount: "un euro", "un millón de euros".
func (g *grammar) many(n amount, u unit) string {
	if value := atoiShort(n.whole); n.frac == "" && value >= 1_000_000 && value%1_000_000 == 0 {
		return g.of("", u.many) + u.many
	}
	return u.name(n.single())
}

// of is the "de" in "tres millones de euros". "mil" goes without it.
func (g *grammar) of(scale, name string) string {
	switch {
	case g.scaleOf == "" || has("mil mille mila", scale):
		return ""
	case g == french && strings.ContainsRune("aeiouh", rune(name[0])):
		return "d'"
	}
	return g.scaleOf + " "
}

// ---- fractions and phone numbers -------------------------------------------

func (t *speller) fraction() bool {
	first := t.digitsEnd(t.i)
	last := t.digitsEnd(first + 1)
	if t.at(first) != '/' || last == first+1 || !t.ends(last) || t.at(last) == '/' || last-t.i > 9 {
		return false
	}
	if words := t.g.halves[t.s[t.i:last]]; words != "" {
		t.sayPart(words, last)
		return true
	}
	left, right := t.s[t.i:first], t.s[first+1:last]
	over := " " + t.g.over + " "
	if isRecent(left) || isRecent(right) { // 2023/24, Ley 39/2015
		over = " "
	}
	t.say(t.yearOrCode(left)+over+t.yearOrCode(right), last)
	return true
}

func (t *speller) yearOrCode(digits string) string {
	if isYear(digits) {
		return t.yearWords(digits)
	}
	return t.g.code(digits)
}

// sayPart reads a fraction with a name, and the unit behind it: "un quart de litre".
func (t *speller) sayPart(words string, end int) {
	half := t.s[t.i:end] == "1/2"
	at := end
	if t.at(at) == ' ' {
		at++
	}
	key := longest(t.g.units, t.from(at))
	u, f := t.g.units[key], t.g.noun(t.wordAfter(end))
	if key != "" {
		f = u.form
	}
	if half && f == feminine && t.g.halfFeminine != "" {
		words = t.g.halfFeminine
	}
	mixed := t.spoken > 0 && t.spoken == t.i-1 // 2 1/2
	if mixed {
		words = t.g.signs['&'] + " " + words
		switch {
		case t.g == german && half: // zweieinhalb
			words = "einhalb"
		case t.g == french:
			words = strings.NewReplacer("un demi", "demi", "une demi", "demie").Replace(words)
		}
	}
	if key != "" && key != "x" {
		end = t.keyEnd(key, at)
		switch {
		case mixed:
			words += " " + u.many
		case half:
			words += " " + u.one
		default:
			words += " " + t.g.of("", u.one) + u.one
		}
	}
	t.say(words, end)
}

var (
	phonePattern = regexp.MustCompile(`^\+?\d+(?: ?\(0\) ?\d+)?(?:(?:[ ./-]| [/–-] )\d+){1,14}`)
	areaCode     = regexp.MustCompile(`\(\d+\) ?$`) // (030) 12 34 56
	codePattern  = regexp.MustCompile(`^\d+(?:(?:-\d+){2,8}|-0\d{2,})`)
)

// phone reads groups of digits that start with 0 or + or stand behind an area
// code, and numbers that look like one in the country.
func (t *speller) phone() bool {
	if t.g.phones != nil {
		if number := t.g.phones.FindString(t.s[t.i:]); t.isPhone(number) && t.ends(t.i+len(number)) {
			t.sayGroups(number)
			return true
		}
	}
	if c := t.s[t.i]; c != '0' && c != '+' && !areaCode.MatchString(t.s[max(0, t.i-7):t.i]) {
		return false
	}
	number := phonePattern.FindString(t.s[t.i:])
	if !t.isPhone(number) {
		return false
	}
	t.sayGroups(number)
	return true
}

// isPhone tells a phone number from an amount, a date and a time.
func (t *speller) isPhone(number string) bool {
	total := 0
	for i := range len(number) {
		if isDigit(number[i]) {
			total++
		}
	}
	if total < 7 || total > 15 || strings.HasPrefix(number, "0.") || strings.HasSuffix(number, " 000") || t.amountFollows(t.i+len(number)) {
		return false
	}
	if number[0] == '+' { // +1.500.000
		n := t.scan(t.i + 1)
		return !n.grouped || total > 9
	}
	if c, ok := t.clockAt(t.i); ok && t.isTime(c) { // 08.30-12.30 Uhr
		return false
	}
	m := fullDatePattern.FindStringSubmatch(number)
	return m == nil || m[2] != m[4] || !isDate(atoi(m[1]), atoi(m[3])) || strings.HasPrefix(number[len(m[0]):], m[2])
}

// codeNumber reads 978-3-16-148410-0 and 4711-0815.
func (t *speller) codeNumber() bool {
	number := codePattern.FindString(t.s[t.i:])
	if number == "" || !t.ends(t.i+len(number)) {
		return false
	}
	t.sayGroups(number)
	return true
}

// sayGroups reads groups of digits with a pause between them.
func (t *speller) sayGroups(number string) {
	groups := strings.FieldsFunc(number, func(r rune) bool { return !isDigit(byte(r)) })
	for i, g := range groups {
		if len(g) > 2 {
			groups[i] = t.g.digits(g)
		} else {
			groups[i] = t.g.code(g)
		}
	}
	words := strings.Join(groups, ", ")
	if number[0] == '+' {
		words = t.g.signs['+'] + " " + words
	}
	t.say(words, t.i+len(number))
}
