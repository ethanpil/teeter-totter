// Package numbers writes numbers as words in French, German, Spanish, Italian,
// Portuguese and Dutch, for models that cannot read digits: amounts, money,
// percentages, ordinals, dates, times and measures. Signs such as & and + become
// words too. Everything else stays as it is.
//
// It follows common usage and looks at the words around a number to guess its
// grammar. English has its own rules in internal/text.
package numbers

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var grammars = map[string]*grammar{
	"fr": french, "de": german, "es": spanish, "it": italian, "pt": portuguese, "pt-pt": europeanPortuguese, "nl": dutch,
}

func grammarOf(language string) *grammar {
	language = strings.ToLower(language)
	if g := grammars[language]; g != nil {
		return g
	}
	base, _, _ := strings.Cut(language, "-")
	return grammars[base]
}

// Spell writes the numbers and signs of a text as words. language is a BCP 47
// code. Text in a language without rules comes back unchanged.
func Spell(text, language string) string {
	g := grammarOf(language)
	if g == nil {
		return text
	}
	t := speller{g: g, s: plain.Replace(text)}
	t.b.Grow(len(text) + len(text)/4)
	for t.i < len(t.s) {
		if !t.step() {
			_, n := utf8.DecodeRuneInString(t.s[t.i:])
			t.copy(t.i + n)
		}
	}
	return t.b.String()
}

// plain replaces variants that mean the same, so that the rules need to know
// only one form.
var plain = strings.NewReplacer("½", " 1/2", "¼", " 1/4", "¾", " 3/4", "⅓", " 1/3", "⅔", " 2/3",
	"℃", "°C", "℉", "°F", "\u2212", "-", "\u00a0", " ", "\u202f", " ", "\u2009", " ")

// speller walks through the text once. At each place the first rule that fits
// writes its words.
type speller struct {
	g      *grammar
	s      string
	i      int // next byte to read
	b      strings.Builder
	last   rune // last character written
	spoken int  // where the last number that was read ended, or 0
}

// say writes words in place of what is read, kept apart from their neighbours.
func (t *speller) say(words string, end int) {
	first, _ := utf8.DecodeRuneInString(words)
	if isWord(t.last) && isWord(first) {
		t.b.WriteByte(' ')
	}
	t.b.WriteString(words)
	t.last, _ = utf8.DecodeLastRuneInString(words)
	t.i, t.spoken = end, end
}

// copy writes the source up to end unchanged.
func (t *speller) copy(end int) {
	first, _ := utf8.DecodeRuneInString(t.s[t.i:])
	if t.spoken == t.i && isWord(t.last) && isWord(first) {
		t.b.WriteByte(' ')
	}
	t.b.WriteString(t.s[t.i:end])
	t.last, _ = utf8.DecodeLastRuneInString(t.s[t.i:end])
	t.i = end
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func startsUpper(word string) bool {
	r, _ := utf8.DecodeRuneInString(word)
	return unicode.IsUpper(r)
}

func (t *speller) at(j int) byte {
	if j < 0 || j >= len(t.s) {
		return 0
	}
	return t.s[j]
}

// from returns the rest of the text at j.
func (t *speller) from(j int) string { return t.s[min(j, len(t.s)):] }

// ends reports whether a word or number ends at j.
func (t *speller) ends(j int) bool {
	r, _ := utf8.DecodeRuneInString(t.from(j))
	return !isWord(r)
}

// wordBefore returns the word in front of the reading position.
func (t *speller) wordBefore() string {
	s := strings.TrimRight(t.s[:t.i], " ")
	return s[strings.LastIndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })+1:]
}

// wordAfter returns the word that follows a space at j, or "".
func (t *speller) wordAfter(j int) string {
	if t.at(j) != ' ' {
		return ""
	}
	s := t.s[j+1:]
	if end := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }); end >= 0 {
		s = s[:end]
	}
	return s
}

// longest finds the longest key of a table that s starts with. A key that ends
// with a letter must not go on as a longer word.
func longest[T any](table map[string]T, s string) (key string) {
	for k := range table {
		if len(k) <= len(key) || !strings.HasPrefix(s, k) {
			continue
		}
		last, _ := utf8.DecodeLastRuneInString(k)
		next, _ := utf8.DecodeRuneInString(s[len(k):])
		if !unicode.IsLetter(last) || !isWord(next) {
			key = k
		}
	}
	return key
}

func (t *speller) step() bool {
	c := t.s[t.i]
	switch {
	case isDigit(c):
		return t.phone() || t.fullDate() || t.isoDate() || t.dayAndMonth() || t.shortDate() || t.time() || t.hours() ||
			t.fraction() || t.number()
	case c == '-' || strings.HasPrefix(t.s[t.i:], "–"):
		return t.dash()
	case c == '+' && t.phone():
		return true
	case c == ' ' && t.rangeAhead():
		return true
	}
	return t.money() || t.shortForm() || t.sign()
}

// ---- signs -----------------------------------------------------------------

// dash reads "-5" as minus and "10-20" as "10 to 20".
func (t *speller) dash() bool {
	end := t.i + 1
	if t.s[t.i] != '-' {
		end = t.i + len("–")
	}
	before := t.at(t.i - 1)
	switch {
	case !isDigit(t.at(end)):
		return false
	case t.spoken == t.i && t.i > 0:
		t.say(" "+t.g.to+" ", end)
		return true
	case t.i == 0 || before == ' ' || before == '(' || before == '\n':
		t.say(t.g.minus+" ", end)
		return true
	}
	return false
}

// rangeAhead reads "10 – 20" and "10 - 20".
func (t *speller) rangeAhead() bool {
	rest := t.s[t.i:]
	for _, dash := range []string{" – ", " - "} {
		if t.spoken == t.i && t.i > 0 && strings.HasPrefix(rest, dash) && isDigit(t.at(t.i+len(dash))) {
			t.say(" "+t.g.to+" ", t.i+len(dash))
			return true
		}
	}
	return false
}

// shortForm writes out "Nr." before a number.
func (t *speller) shortForm() bool {
	if before, _ := utf8.DecodeLastRuneInString(t.s[:t.i]); isWord(before) {
		return false
	}
	key := longest(t.g.shortForms, t.s[t.i:])
	end := t.i + len(key)
	if key == "" || !isDigit(firstByte(strings.TrimLeft(t.from(end), " "))) {
		return false
	}
	t.say(t.g.shortForms[key], end)
	return true
}

func firstByte(s string) byte {
	if s == "" {
		return 0
	}
	return s[0]
}

func (t *speller) sign() bool {
	r, n := utf8.DecodeRuneInString(t.s[t.i:])
	words := t.g.signs[r]
	switch r {
	case '%':
		words = t.g.percent
	case '‰':
		words = t.g.permille
	}
	if words == "" {
		return false
	}
	t.say(words, t.i+n)
	if next, _ := utf8.DecodeRuneInString(t.from(t.i)); isWord(next) {
		t.b.WriteByte(' ')
		t.last = ' '
	}
	return true
}

// ---- dates and times -------------------------------------------------------

var (
	fullDatePattern  = regexp.MustCompile(`^(\d{1,2})([./-])(\d{1,2})([./-])(\d{4}|\d{2})`)
	isoDatePattern   = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})`)
	shortDatePattern = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})`)
	dottedDate       = regexp.MustCompile(`^(\d{1,2})\. ?(\d{1,2})\.`)
	timePattern      = regexp.MustCompile(`^(\d{1,2})([:.])(\d{2})(?::(\d{2}))?`)
)

func isDate(day, month int) bool { return day >= 1 && day <= 31 && month >= 1 && month <= 12 }

func (t *speller) sayDate(day, month int, year string, end int) {
	if year != "" {
		year = t.yearWords(year)
	}
	t.say(t.g.date(day, t.g.months[month-1], year, t.wordBefore()), end)
}

func (t *speller) fullDate() bool {
	m := fullDatePattern.FindStringSubmatch(t.s[t.i:])
	if m == nil || m[2] != m[4] || !isDate(atoi(m[1]), atoi(m[3])) || !t.ends(t.i+len(m[0])) {
		return false
	}
	t.sayDate(atoi(m[1]), atoi(m[3]), m[5], t.i+len(m[0]))
	return true
}

func (t *speller) isoDate() bool {
	m := isoDatePattern.FindStringSubmatch(t.s[t.i:])
	if m == nil || !isDate(atoi(m[3]), atoi(m[2])) || !t.ends(t.i+len(m[0])) {
		return false
	}
	t.sayDate(atoi(m[3]), atoi(m[2]), m[1], t.i+len(m[0]))
	return true
}

// shortDate reads 25/12 after a word such as "on", and the German "25.12.".
func (t *speller) shortDate() bool {
	m := shortDatePattern.FindStringSubmatch(t.s[t.i:])
	if m == nil && t.g == german {
		m = dottedDate.FindStringSubmatch(t.s[t.i:])
	}
	if m == nil || !has(t.g.dateWords, t.wordBefore()) || !isDate(atoi(m[1]), atoi(m[2])) || !t.ends(t.i+len(m[0])) {
		return false
	}
	t.sayDate(atoi(m[1]), atoi(m[2]), "", t.i+len(m[0]))
	return true
}

// dayAndMonth reads the day in "3. Mai" or "1er mai". The rest follows by itself.
func (t *speller) dayAndMonth() bool {
	end := t.digitsEnd(t.i)
	if end-t.i > 2 {
		return false
	}
	day, suffix := atoi(t.s[t.i:end]), ""
	if t.g == german {
		if t.at(end) != '.' {
			return false
		}
		suffix = "."
	} else if t.g.ordinalMark != nil {
		suffix = t.g.ordinalMark.FindString(t.from(end))
	}
	end += len(suffix)
	rest, ok := strings.CutPrefix(t.from(end), t.g.dayMonth)
	if !ok || day < 1 || day > 31 || !startsWithMonth(t.g.months, rest) {
		return false
	}
	if suffix != "" || day == 1 && t.g.firstOfMay {
		t.say(t.g.ordinal(day, suffix, t.wordBefore()), end)
	} else {
		t.say(t.g.cardinal(day, counting), end)
	}
	return true
}

func startsWithMonth(months []string, s string) bool {
	s = strings.ToLower(s)
	for _, m := range months {
		if rest, ok := strings.CutPrefix(s, strings.ToLower(m)); ok {
			next, _ := utf8.DecodeRuneInString(rest)
			return !isWord(next)
		}
	}
	return false
}

func (t *speller) time() bool {
	m := timePattern.FindStringSubmatch(t.s[t.i:])
	if m == nil || atoi(m[1]) > 24 || atoi(m[3]) > 59 {
		return false
	}
	end := t.i + len(m[0])
	mark := ""
	if t.g.hourMark != nil {
		if mark = t.g.hourMark.FindString(t.from(end)); mark != "" && !t.ends(end+len(mark)) {
			mark = ""
		}
	}
	if !t.ends(end) && mark == "" || m[2] == "." && mark == "" && !has(t.g.clockWords, t.wordBefore()) {
		return false
	}
	words := t.g.clock(atoi(m[1]), atoi(m[3]))
	if m[4] != "" {
		words += " " + t.g.cardinal(atoi(m[4]), counting)
	}
	t.say(words, end+len(mark))
	return true
}

// hours reads 14h30 and 14 h.
func (t *speller) hours() bool {
	if t.g.hours == nil {
		return false
	}
	m := t.g.hours.FindStringSubmatch(t.s[t.i:])
	if m == nil || atoi(m[1]) > 24 || atoi(m[2]) > 59 || !t.ends(t.i+len(m[0])) {
		return false
	}
	t.say(t.g.clock(atoi(m[1]), atoi(m[2])), t.i+len(m[0]))
	return true
}

// ---- amounts ---------------------------------------------------------------

// amount is a number as it stands in the text.
type amount struct {
	whole, frac string // digits before and after the comma
	grouped     bool   // it had marks between the thousands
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
		n.frac = t.s[n.end+1 : fracEnd]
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
// two groups at least, because 1,234 is a decimal number.
func (t *speller) scanGroups(n *amount) {
	for _, mark := range []string{".", " ", "'", "’", ","} {
		groups, end, digits := 0, n.end, n.whole
		for strings.HasPrefix(t.from(end), mark) && t.digitsEnd(end+len(mark)) == end+len(mark)+3 {
			digits += t.s[end+len(mark) : end+len(mark)+3]
			end += len(mark) + 3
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
	if n.frac != "" {
		words += " " + t.g.comma + " " + t.g.decimal(t.g, n.frac)
	}
	return words
}

// yearWords reads a year, written with two or four digits.
func (t *speller) yearWords(digits string) string {
	if y := atoi(digits); t.g.year != nil && isYear(digits) {
		return t.g.year(y)
	}
	return t.g.code(digits)
}

func isYear(digits string) bool { return len(digits) == 4 && digits >= "1100" && digits <= "1999" }

// number reads an amount together with the sign, unit or ending behind it.
func (t *speller) number() bool {
	n := t.scan(t.i)
	if t.ratio(n) || t.chain(n) || t.ordinal(n) || t.amountOf(n) || t.measure(n) {
		return true
	}
	if e := t.g.bareEnding; e != nil && n.frac == "" { // 90er
		if ending := e.FindString(t.from(n.end)); ending != "" && t.ends(n.end+len(ending)) {
			t.say(t.plainNumber(n)+ending, n.end+len(ending))
			return true
		}
	}
	t.say(t.plainNumber(n), n.end)
	return true
}

func (t *speller) plainNumber(n amount) string {
	if n.frac == "" && !n.grouped && isYear(n.whole) {
		return t.yearWords(n.whole)
	}
	f := counting
	if word := t.wordAfter(n.end); word != "" {
		f = t.g.noun(word)
	}
	return t.words(n, f)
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
	words, end := t.g.code(n.whole), n.end
	for t.at(end) == mark && isDigit(t.at(end+1)) {
		next := t.digitsEnd(end + 1)
		words += between + t.g.code(t.s[end+1:next])
		end = next
	}
	t.say(words, end)
	return true
}

func (t *speller) ordinal(n amount) bool {
	if n.frac != "" || len(n.whole) > 3 {
		return false
	}
	suffix := ""
	switch next, _ := utf8.DecodeRuneInString(strings.TrimPrefix(t.from(n.end), ". ")); {
	case t.g == german && t.germanOrdinal(n.end, next):
		suffix = "."
	case t.g.ordinalMark == nil:
		return false
	default:
		suffix = t.g.ordinalMark.FindString(t.from(n.end))
		if suffix == "" || !t.ends(n.end+len(suffix)) || suffix == "°" && t.wordAfter(n.end+len(suffix)) == "" {
			return false
		}
	}
	t.say(t.g.ordinal(atoi(n.whole), suffix, t.wordBefore()), n.end+len(suffix))
	return true
}

// germanOrdinal tells the ordinal in "der 3. Platz" from a number at the end of
// a sentence.
func (t *speller) germanOrdinal(end int, next rune) bool {
	before := t.wordBefore()
	return strings.HasPrefix(t.from(end), ". ") && unicode.IsLetter(next) &&
		(has(germanArticles, before) || has(germanPrepositions, before))
}

// measure reads percentages, degrees and units.
func (t *speller) measure(n amount) bool {
	end := n.end
	if t.at(end) == ' ' {
		end++
	}
	rest := t.from(end)
	for sign, words := range map[string]string{"%": t.g.percent, "‰": t.g.permille} {
		if strings.HasPrefix(rest, sign) {
			t.say(t.words(n, counting)+" "+words, end+len(sign))
			return true
		}
	}
	key := longest(t.g.units, strings.Replace(rest, "° C", "°C", 1))
	if key == "" {
		return false
	}
	if key == "°C" && strings.HasPrefix(rest, "° C") {
		end++
	}
	u := t.g.units[key]
	t.say(t.words(n, u.form)+" "+u.name(n.single()), end+len(key))
	return true
}

// ---- money -----------------------------------------------------------------

// money reads "€ 5,50" when it stands at the sign.
func (t *speller) money() bool {
	if before, _ := utf8.DecodeLastRuneInString(t.s[:t.i]); isWord(before) {
		return false
	}
	sign := longest(t.g.currencies, t.s[t.i:])
	if sign == "" {
		return false
	}
	at := t.i + len(sign)
	if t.at(at) == ' ' {
		at++
	}
	c := t.g.currencies[sign]
	if !isDigit(t.at(at)) {
		t.say(c.many, t.i+len(sign))
		return true
	}
	n := t.scan(at)
	scale, end := t.scaleAfter(n.end)
	t.say(t.price(n, scale, c), end)
	return true
}

// amountOf reads "5,50 €" and "3 millions".
func (t *speller) amountOf(n amount) bool {
	scale, end := t.scaleAfter(n.end)
	if t.at(end) == ' ' {
		end++
	}
	sign := longest(t.g.currencies, t.from(end))
	if sign == "" && scale == "" {
		return false
	}
	if sign == "" { // 2,5 Mrd. Euro
		_, end = t.scaleAfter(n.end)
		t.say(t.words(n, masculine)+" "+scale, end)
		return true
	}
	t.say(t.price(n, scale, t.g.currencies[sign]), end+len(sign))
	return true
}

// scaleAfter finds a word such as "millions" at j.
func (t *speller) scaleAfter(j int) (word string, end int) {
	at := j
	if t.at(at) == ' ' {
		at++
	}
	key := longest(t.g.scales, t.from(at))
	if key == "" {
		return "", j
	}
	return t.g.scales[key], at + len(key)
}

func (t *speller) price(n amount, scale string, c currency) string {
	if scale != "" {
		return t.words(n, masculine) + " " + scale + " " + t.g.of(scale, c.many) + c.many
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
	case g.scaleOf == "" || scale == "mil":
		return ""
	case g == french && strings.ContainsRune("aeiou", rune(name[0])):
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
		if t.spoken > 0 && t.spoken == t.i-1 { // 2 1/2
			words = t.g.signs['&'] + " " + words
			if t.g == french {
				words = strings.Replace(words, "un demi", "demi", 1)
			}
		}
		t.say(words, last)
		return true
	}
	t.say(t.g.code(t.s[t.i:first])+" "+t.g.over+" "+t.g.code(t.s[first+1:last]), last)
	return true
}

var phonePattern = regexp.MustCompile(`^\+?\d+(?:[ ./-]\d+){1,14}`)

// phone reads groups of digits that start with 0 or +, pausing between them.
func (t *speller) phone() bool {
	if c := t.s[t.i]; c != '0' && c != '+' {
		return false
	}
	number := phonePattern.FindString(t.s[t.i:])
	groups := strings.FieldsFunc(number, func(r rune) bool { return !isDigit(byte(r)) })
	total := len(strings.Join(groups, ""))
	if number == "" || total < 7 || total > 15 || fullDatePattern.MatchString(number) {
		return false
	}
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
	return true
}
