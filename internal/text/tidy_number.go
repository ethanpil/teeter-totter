package text

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// number says the number at the reading position, together with what belongs to
// it: a date, a time, a unit, a price.
func (t *tidier) number() {
	if unicode.IsLetter(t.before()) && t.i != t.joined { // MP3 and H2O, but not 10x15
		end := digitsEnd(t.s, t.i)
		t.say(t.cardinal(t.s[t.i:end]), end)
		return
	}
	if t.s[t.i] != '.' && (t.letterCode() || t.zipCode() || t.compound()) {
		return
	}
	n := scanNumber(t.s, t.i)
	if n.frac == "" && t.wholeNumber(n) {
		return
	}
	words := t.words(n)
	if t.rangeTo(words, n.end) {
		return
	}
	if end, scale := magnitude(t.s, n.end); scale != "" && !t.isCompany(n, end) {
		t.say(words+" "+scale, end)
		return
	}
	if t.unit(words, n) {
		return
	}
	switch {
	case digitCodes[strings.ToLower(wordBefore(t.s, t.i))] && !n.grouped && n.frac == "":
		words = spellDigits(n.whole)
	case len(n.whole) == 3 && n.whole[1:] == "11" && reDialled.MatchString(t.recent()): // call 911
		words = spellDigits(n.whole)
	case isLocalNumber(n) && reDialled.MatchString(t.recent()): // call 5551234
		words = spellDigits(n.whole[:3]) + ", " + spellDigits(n.whole[3:])
	case n.isYear() && !t.isSize():
		words = t.year(n.whole)
	}
	t.say(words, n.end)
}

// compound says what is made of several numbers. The character after the first
// one tells which rules can apply, which saves trying them all.
func (t *tidier) compound() bool {
	switch t.at(digitsEnd(t.s, t.i)) {
	case ':':
		return t.clock()
	case '/':
		return t.date() || t.season() || t.fraction()
	case '.':
		return t.date() || t.dottedTime() || t.rating() || t.ratio(t.s[t.i:]) || t.phone() || t.dotted()
	case '-':
		return t.date() || t.vanityNumber() || t.phone() || t.season()
	case ' ':
		return t.phone() || t.duration()
	case ')', '(':
		return t.phone()
	case 'h', 'm':
		return t.duration()
	case "–"[0]:
		return t.season()
	}
	return false
}

var reDialled = regexp.MustCompile(`(?i)\b(?:call(?:ed|ing|s)?|dial(?:l?ed|l?ing|s)?|tel(?:ephone)?|phone|fax)[.:]? $`)

// isLocalNumber spots seven digits that may be a phone number, but not 5000000.
func isLocalNumber(n amount) bool {
	return len(n.whole) == 7 && !n.grouped && n.frac == "" && n.whole[0] > '1' && !strings.HasSuffix(n.whole, "000")
}

// letterCodes are numbers with a letter that have a reading of their own.
var letterCodes = map[string]string{
	"401a": "four oh one a", "401k": "four oh one k", "403b": "four oh three b", "457b": "four fifty-seven b",
	"501c": "five oh one c", "720p": "seven twenty p", "1080p": "ten eighty p", "1080i": "ten eighty i",
	"1440p": "fourteen forty p", "2160p": "twenty-one sixty p",
}

var reLetterCode = regexp.MustCompile(`^(\d{3,4})(?:([A-Za-z])|\(([A-Za-z])\))(?:\(?(\d)\)?)?(s)?`)

// letterCode says "401k", "401(k)s", "501(c)(3)" and "501c3".
func (t *tidier) letterCode() bool {
	if c := t.at(digitsEnd(t.s, t.i)); c != '(' && !isASCIILetter(c) {
		return false
	}
	m := reLetterCode.FindStringSubmatch(t.s[t.i:])
	if m == nil {
		return false
	}
	words, end := letterCodes[m[1]+strings.ToLower(m[2]+m[3])], t.i+len(m[0])
	if words == "" || isWordRune(firstRune(t.s[end:])) {
		return false
	}
	if m[4] != "" {
		words += " " + t.cardinal(m[4])
	}
	if m[5] != "" {
		words += "'s"
	}
	t.say(words, end)
	return true
}

var (
	reZip         = regexp.MustCompile(`^(\d{5})(?:-(\d{4}))?\b`)
	reStateBefore = regexp.MustCompile(`, (?:A[KLRZ]|C[AOT]|D[CE]|FL|GA|HI|I[ADLN]|K[SY]|LA|M[ADEINOST]|N[CDEHJMVY]|O[HKR]|PA|RI|S[CD]|T[NX]|UT|V[AT]|W[AIVY]) $`)
)

// zipCode reads the end of an address, as in "Springfield, IL 62704".
func (t *tidier) zipCode() bool {
	if digitsEnd(t.s, t.i) != t.i+5 {
		return false
	}
	m := reZip.FindStringSubmatch(t.s[t.i:])
	if m == nil || !reStateBefore.MatchString(t.recent()) {
		return false
	}
	words := spellDigits(m[1])
	if m[2] != "" {
		words += ", " + spellDigits(m[2])
	}
	t.say(words, t.i+len(m[0]))
	return true
}

// digitCodes are words before a number that is read digit by digit.
var digitCodes = wordSet(`zip pin code postcode passcode password`)

// amount is a number as written, without its thousands commas.
type amount struct {
	whole, frac string
	grouped     bool // it had thousands commas
	end         int
}

func (n amount) isYear() bool { return !n.grouped && n.frac == "" && isYear(n.whole) }
func (n amount) isOne() bool  { return n.whole == "1" && n.frac == "" }

func scanNumber(s string, i int) amount {
	end := digitsEnd(s, i)
	n := amount{whole: s[i:end]}
	if len(n.whole) >= 1 && len(n.whole) <= 3 && n.whole[0] != '0' {
		for end < len(s) && s[end] == ',' && digitsEnd(s, end+1) == end+4 {
			n.whole += s[end+1 : end+4]
			n.grouped = true
			end += 4
		}
		if stop := spacedGroups(s, i, end); stop > end && !n.grouped {
			n.whole = strings.ReplaceAll(s[i:stop], " ", "")
			n.grouped = true
			end = stop
		}
	}
	if end+1 < len(s) && s[end] == '.' && isDigit(s[end+1]) {
		stop := digitsEnd(s, end+1)
		n.frac = s[end+1 : stop]
		end = stop
	}
	n.end = end
	return n
}

// spacedGroups returns the end of the thousands behind the digits from i to end,
// as in "10 000". Numbers that only stand side by side look the same, so the last
// group must be 000, or a currency must go with it.
func spacedGroups(s string, i, end int) int {
	stop := end
	for stop < len(s) && s[stop] == ' ' && digitsEnd(s, stop+1) == stop+4 {
		stop += 4
		if stop-end > 4*4 { // a list of numbers
			return end
		}
	}
	if stop == end || strings.HasSuffix(s[:stop], " 000") {
		return stop
	}
	behind := strings.TrimPrefix(s[stop:], " ")
	if r, n := utf8.DecodeRuneInString(behind); isCurrency(r) && !isDigit(firstByte(behind[n:])) {
		return stop
	}
	if _, u, _ := unitAt(s, stop); u == nil && isCurrency(lastRune(strings.TrimSuffix(s[:i], " "))) { // not in "$5 250g"
		return stop
	}
	return end
}

func (t *tidier) words(n amount) string {
	whole := ""
	if n.grouped {
		whole = t.grouped(n.whole)
	} else if n.whole != "" {
		whole = t.cardinal(n.whole)
	}
	if n.frac == "" {
		return whole
	}
	return strings.TrimSpace(whole + " point " + spellDigits(n.frac))
}

// wholeNumber handles what only whole numbers can be: ordinals, decades, days
// before a month, hours, and mixed fractions.
func (t *tidier) wholeNumber(n amount) bool {
	rest := t.s[n.end:]
	if rest == "" || strings.IndexByte(" '.-", rest[0]) < 0 && !isASCIILetter(rest[0]) {
		return false
	}
	if t.stone(n) || t.feetAndInches(n) {
		return true
	}
	if m := reOrdinal.FindString(rest); m != "" {
		t.say(t.ordinal(n.whole), n.end+len(m))
		return true
	}
	if m := rePlural.FindString(rest); m != "" && t.isPlural(n, m) {
		t.manyEnd = n.end + len(m)
		t.say(t.plural(n), t.manyEnd)
		t.rangeAfter()
		return true
	}
	if m := reFortyNiners.FindString(rest); m != "" && len(n.whole) == 2 && n.whole[1] != '0' {
		t.say(strings.TrimSuffix(t.cardinal(n.whole), "e")+m, n.end+len(m))
		return true
	}
	if v := t.dayOfMonth(n); v != "" {
		t.say(v, n.end)
		return true
	}
	if spoken, m := meridiem(t, n.end); m > n.end && len(n.whole) <= 2 && atoi(n.whole) >= 1 && atoi(n.whole) <= 12 {
		t.say(t.grouped(n.whole)+spoken, m)
		t.rangeAfter()
		return true
	}
	if !isDigit(t.at(n.end + 1)) { // the rest starts with a mark and a digit
		return false
	}
	if m := reMixed.FindStringSubmatch(rest); m != nil && len(m[1]) <= len(m[2]) && atoi(m[1]) < atoi(m[2]) {
		part := t.fractionWords(m[1], m[2])
		if part == "one half" {
			part = "a half"
		} else if part == "one quarter" {
			part = "a quarter"
		}
		words, end := t.cardinal(n.whole)+" and "+part, n.end+len(m[0])
		if !t.unit(words, amount{end: end}) {
			t.say(words, end)
		}
		return true
	}
	return false
}

// stone reads the weights "12st 5lb" and "2st". After 1 and 21, "st" makes an
// ordinal.
func (t *tidier) stone(n amount) bool {
	m := reStone.FindStringSubmatch(t.s[n.end:])
	if m == nil || len(n.whole) > 2 || atoi(n.whole) < 2 || atoi(n.whole) > 40 {
		return false
	}
	if m[2] == "" && (m[1] != "st" || n.whole != "11" && n.whole[len(n.whole)-1] == '1') {
		return false
	}
	t.say(t.cardinal(n.whole)+" stone", n.end+len(m[1]))
	return true
}

// feetAndInches reads heights: 5'11", 6'4, 6ft2 and "5 ft 11 in".
func (t *tidier) feetAndInches(n amount) bool {
	m := reFeetInches.FindStringSubmatch(t.s[n.end:])
	if m == nil || len(n.whole) > 2 {
		return false
	}
	inches := m[1] + m[2] + m[3] + m[4]
	height := n.whole >= "4" && n.whole <= "7" && len(n.whole) == 1
	switch {
	case atoi(inches) > 11,
		m[1] != "" && len(n.whole) > 1,
		m[2] != "" && !height,
		(m[3] == "2" || m[3] == "3") && !height: // 100ft2 is an area
		return false
	}
	if strings.HasSuffix(m[0], `"`) {
		t.quotes--
	}
	end := n.end + len(m[0])
	if strings.HasSuffix(m[0], "in") {
		end = t.afterStop(end)
	}
	t.say(t.cardinal(n.whole)+" foot "+t.cardinal(inches), end)
	return true
}

var (
	reOrdinal    = regexp.MustCompile(`^(?i:st|nd|rd|th)\b`)
	rePlural     = regexp.MustCompile(`^'?s\b`)
	reMixed      = regexp.MustCompile(`^[ -](\d{1,2})/(\d{1,3})(?:(?:st|nd|rd|th)s?)?\b`)
	reStone      = regexp.MustCompile(`^( ?st)( \d{1,2} ?lbs?)?\b`)
	reFeetInches = regexp.MustCompile(`^(?:' ?(\d{1,2})(?:"|'')|'(\d{1,2})\b|ft(\d{1,2})(?:"| ?in\b|\b)| ft (\d{1,2}) in\b)`)
	reRange      = regexp.MustCompile(`^(?:[-–—]| [–—] ?)(\d)`)
	reISODate    = regexp.MustCompile(`^(\d{4})[-/](\d{1,2})[-/](\d{1,2})(?:T(\d\d:\d\d)|\b)`)
	reDate       = regexp.MustCompile(`^(\d{1,2})([-/.])(\d{1,2})[-/.](\d{4}|\d{2})\b`)
	reRaceTime   = regexp.MustCompile(`^(\d{1,2}):([0-5]\d)\.(\d{1,3})\b`)
	reClock      = regexp.MustCompile(`^(\d{1,2}):(\d{2})(?::(\d{2}))?`)
	reRatio      = regexp.MustCompile(`^(\d+(?:\.\d+)?):(\d)`)
	reFraction   = regexp.MustCompile(`^(\d+)/(\d+)((?:st|nd|rd|th)s?)?\b`)
	reSeason     = regexp.MustCompile(`^(\d{4})([-–/])(\d{4}|\d{2})\b`)
	reRating     = regexp.MustCompile(`^(\d+\.\d+)/(\d+)\b`)
	reDottedTime = regexp.MustCompile(`^(\d{1,2})\.([0-5]\d)(?:(?: ?[-–] ?| to | and )\d{1,2}\.[0-5]\d)? ?[AaPp]\.?[Mm]\b`)
	reDuration   = regexp.MustCompile(`^(?:(\d+) ?h(?:(?:ou)?rs?)? ?)?(\d{1,2}) ?m(?:ins?)?(?: ?(\d{1,2}(?:\.\d+)?) ?s(?:ecs?)?)?\b`)

	reFortyNiners = regexp.MustCompile(`^ers?\b`)
)

const decadeWords = `music|songs?|hits|pop|rock|bands?|disco|fashion|styles?|look|vibes?|movies?|films?|sitcoms?|icons?|era|kids?|diner|party|nostalgia|themed`

var (
	reDecadeBefore = regexp.MustCompile(`(?i)\b(?:the|his|her|their|my|our|your|early|mid|middle|late|low|lower|high|upper)[ -]$`)
	reDecadeAfter  = regexp.MustCompile(`^'?s[ -](?:` + decadeWords + `)\b`)
	// Words that tell seconds from decades: "wait 90s", "60-90s", "the 30s timer".
	reSecondsBefore = regexp.MustCompile(`(?i)(?:\b(?:for|in|to|from|by|a|every|another|after|within|wait|hold|rest|about|around|only|under|over|than|least|most|takes?|took|lasts?|lasted) |\b\d{1,3} ?[-–] ?)$`)
	reSecondsAfter  = regexp.MustCompile(`^s (?:timers?|timeouts?|delays?|limits?|marks?|breaks?|pauses?|rests?|intervals?|windows?|clips?|ads?|videos?|countdown|cooldown|exposure)\b`)
	reManyOf        = regexp.MustCompile(`^s of (?:[a-z]+s|people)\b`)
	// Words before things that are called by their number: "a pair of 8s", "B-52s".
	reCountBefore = regexp.MustCompile(`(?i)\b(?:pairs? of|sizes?|all|two|three|four|five) $`)
	reModelBefore = regexp.MustCompile(`(?:[A-Z]-|\b(?:Boeing|Airbus|Cessna|Porsche|Ferrari|BMW) )$`)
)

// isPlural tells the decades and ages in "the 1990s" and "his 30s" from the
// seconds in "wait 30s". ending is what stands behind the number: "s" or "'s".
func (t *tidier) isPlural(n amount, ending string) bool {
	rest := t.s[n.end:]
	switch {
	case ending == "'s", n.isYear(), t.countsThings(n), n.grouped && strings.HasPrefix(rest, "s of "):
		return true
	case len(n.whole) < 2 || !strings.HasSuffix(n.whole, "0"), reSecondsAfter.MatchString(rest):
		return false
	case t.before() == '\'', reDecadeBefore.MatchString(t.recent()), reDecadeAfter.MatchString(rest):
		return true
	case roundNumbers[n.whole] != "":
		return reManyOf.MatchString(rest) || n.whole != "10" && strings.HasPrefix(rest, "s of ")
	}
	return len(n.whole) == 2 && n.whole >= "70" && !reSecondsBefore.MatchString(t.recent())
}

// countsThings spots numbers that are names: "a pair of 8s", "Boeing 747s".
func (t *tidier) countsThings(n amount) bool {
	small := len(n.whole) == 1 || n.whole == "10"
	named := t.continues(t.manyEnd) || reModelBefore.MatchString(t.recent()) || small && reCountBefore.MatchString(t.recent())
	return named && !reSecondsAfter.MatchString(t.s[n.end:])
}

// roundNumbers are said without "one" in the plural: "100s of people".
var roundNumbers = map[string]string{
	"10": "tens", "100": "hundreds", "1000": "thousands", "10000": "tens of thousands", "100000": "hundreds of thousands", "1000000": "millions",
}

func (t *tidier) plural(n amount) string {
	switch {
	case n.whole == "00": // the '00s
		return "two thousands"
	case roundNumbers[n.whole] != "":
		return roundNumbers[n.whole]
	case n.isYear():
		return pluralNumber(t.year(n.whole))
	}
	return pluralNumber(t.cardinal(n.whole))
}

// rangeTo says "10-20" as "ten to twenty" and leaves the second number to be
// read next, so that it can bring its unit.
func (t *tidier) rangeTo(first string, end int) bool {
	m := ""
	if c := t.at(end); c == '-' || c == ' ' || c >= utf8.RuneSelf {
		m = reRange.FindString(t.s[end:])
	}
	if m == "" {
		return false
	}
	n, next := scanNumber(t.s, t.i), end+len(m)-1
	if n.isYear() {
		first = t.year(n.whole)
	}
	switch second := scanNumber(t.s, next); {
	case atoi(n.whole) >= atoi(second.whole) && reResult.MatchString(t.s[second.end:]): // 10-5=5, but not "Ages 5-10 = $5"
		first += " minus"
	case !t.isShare(n, second):
		first += " to"
	}
	t.goOn(first, next)
	return true
}

var reResult = regexp.MustCompile(`^ ?= ?\d`)

var reShared = regexp.MustCompile(`^[ -](?:splits?|chances?|odds|rules?|ratios?|mix(?:ture)?|blend|deal|partnership|shares?|vote|majority|weight(?:ing)?|allocation|portfolio|principle|basis|custody|ownership)\b`)

// isShare spots "50-50" and "a 60-40 split", where the dash is not said. "40-60
// people" is a range.
func (t *tidier) isShare(a, b amount) bool {
	return len(a.whole) == 2 && len(b.whole) == 2 && a.frac+b.frac == "" && atoi(a.whole)+atoi(b.whole) == 100 &&
		(a.whole == "50" || reShared.MatchString(t.s[b.end:]))
}

// goOn says words that end with "to" or "by". The number at end belongs to the
// same amount.
func (t *tidier) goOn(words string, end int) {
	start := t.amountStart()
	t.say(words, end)
	t.joinedFrom, t.joined = start, end
}

// isSize reports whether the number is the 2048 in "1024x2048".
func (t *tidier) isSize() bool {
	before := strings.TrimRight(t.s[t.amountStart():t.i], " ")
	return strings.HasSuffix(before, "x") || strings.HasSuffix(before, "×")
}

// amountStart is where the amount at the reading position begins: at the 10 in
// "10x15 cm" and "10-15 cm".
func (t *tidier) amountStart() int {
	if t.i == t.joined {
		return t.joinedFrom
	}
	return t.i
}

// rangeAfter says "to" for the dash that joins a time, a decade or a fraction to
// a number.
func (t *tidier) rangeAfter() {
	if m := reRange.FindString(t.s[t.i:]); m != "" {
		t.goOn("to", t.i+len(m)-1)
	}
}

// ---- dates and times -------------------------------------------------------

func (t *tidier) date() bool {
	rest := t.s[t.i:]
	if m := reISODate.FindStringSubmatch(rest); m != nil && validDay(m[2], m[3]) {
		end := t.i + len(m[0])
		if m[4] != "" {
			end -= len(m[4]) + 1
		}
		t.sayDate(m[2], m[3], m[1], end)
		if m[4] != "" {
			t.say("at", end+1)
			t.clock()
		}
		return true
	}
	if m := reDate.FindStringSubmatch(rest); m != nil && strings.Count(m[0], m[2]) == 2 {
		year := m[4]
		if len(year) == 2 {
			if m[2] != "/" {
				return false
			}
			year = century(year) + year
		}
		month, day := m[1], m[3]
		if (m[2] == "." || !t.american) && validDay(day, month) || !validDay(month, day) {
			month, day = day, month
		}
		if isYear(year) && validDay(month, day) {
			t.sayDate(month, day, year, t.i+len(m[0]))
			return true
		}
	}
	return t.dateWithoutYear(rest)
}

// century guesses the first half of a two-digit year.
func century(year string) string {
	if year < "50" {
		return "20"
	}
	return "19"
}

// dateWithoutYear reads 12/25, if isDate says that it is a date.
func (t *tidier) dateWithoutYear(rest string) bool {
	m := reFraction.FindStringSubmatch(rest)
	if m == nil || m[3] != "" || len(m[1]) > 2 || len(m[2]) > 2 {
		return false
	}
	if !t.isDate(m[1], m[2], t.i+len(m[0])) {
		return false
	}
	month, day := m[1], m[2]
	if !t.american && validDay(day, month) || !validDay(month, day) {
		month, day = day, month
	}
	if !validDay(month, day) {
		return false
	}
	t.sayDate(month, day, "", t.i+len(m[0]))
	return true
}

var (
	// Even 1/2 is a date after these words.
	wordsOfDates = wordSet(`on until till since before through thru dated due`)
	daysOfWeek   = wordSet(`Mon Tue Tues Wed Thu Thur Thurs Fri Sat Sun Monday Tuesday Wednesday Thursday Friday Saturday Sunday`)
	reDeadline   = regexp.MustCompile(`(?i)\b(?:(?:due|rsvp|reply|respond|return|register|submit|pay|paid) by|deadline is|effective|expires?|starts?|begins?|ends?) $`)
	// These stand before dates and fractions alike.
	wordsOfEither = wordSet(`by after from`)

	reDateThrough  = regexp.MustCompile(`^ (?:through|thru|until|till) \d{1,2}/\d{1,2}\b`)
	reDateRangeEnd = regexp.MustCompile(`^ ?(?:to|through|thru|until|[-–]) ?(\d{1,2})/(\d{1,2})\b`)
	// rePartOf finds what only follows a fraction: "1/2 of", "1/2 an hour", "1/2-inch", `1/2" pipe`.
	rePartOf = regexp.MustCompile(`^(?:-[A-Za-z]|" ?[a-z]| (?:is (?:left|gone)|remains?|of|off|full|empty|way|done|price|size|speed|(?:an? )?(?:cup|teaspoon|tablespoon|ounce|pound|gram|inch|` +
		`foot|feet|yard|mile|acre|hour|minute|second|day|week|month|year|century|point|percent|pill|tablet|dose|serving|tank|star|time)(?:e?s)?)\b)`)
)

// isDate decides whether a/b, which ends at end, is a date without a year. That
// takes a leading zero or a word such as "on" before it. After a word such as
// "by" a common fraction wins: "reduced by 1/2", but "by 12/25".
func (t *tidier) isDate(a, b string, end int) bool {
	if a[0] == '0' || b[0] == '0' {
		return true
	}
	sure := t.afterDateWord() || t.continues(t.dateEnd) || reDateThrough.MatchString(t.s[end:]) && (validDay(a, b) || validDay(b, a))
	if !sure && !wordsOfEither[strings.ToLower(wordBefore(t.s, t.i))] {
		return false
	}
	if _, unit, _ := unitAt(t.s, end); unit != nil || rePartOf.MatchString(t.s[end:]) || t.untilPart(end) {
		return false
	}
	if sure || !isCommonFraction(a, b) {
		return true
	}
	m := reDateRangeEnd.FindStringSubmatch(t.s[end:]) // from 1/5 to 1/20
	return m != nil && !isCommonFraction(m[1], m[2]) && (validDay(m[1], m[2]) || validDay(m[2], m[1]))
}

// untilPart spots "until 1/2 the liquid is gone". After other words, as in
// "on 1/2 the shop opens", it is a date.
func (t *tidier) untilPart(end int) bool {
	word := strings.ToLower(wordBefore(t.s, t.i))
	return (word == "until" || word == "till") && strings.HasPrefix(t.s[end:], " the ")
}

func (t *tidier) afterDateWord() bool {
	if wordsOfDates[strings.ToLower(wordBefore(t.s, t.i))] || reDeadline.MatchString(t.recent()) {
		return true
	}
	day := strings.TrimRight(t.recent(), " .,") // Tues. 3/14
	return daysOfWeek[wordBefore(day, len(day))]
}

// isCommonFraction leaves out the likes of 1/15, which are more often dates.
func isCommonFraction(a, b string) bool {
	return isFraction(atoi(a), atoi(b)) && (atoi(b) <= 8 || atoi(b) == 10 || atoi(b) == 16)
}

func validDay(month, day string) bool {
	m, d := atoi(month), atoi(day)
	return m >= 1 && m <= 12 && d >= 1 && d <= 31
}

func (t *tidier) sayDate(month, day, year string, end int) {
	words := monthNames[atoi(month)-1] + " " + t.ordinal(day)
	if !t.american {
		words = t.ordinal(day) + " of " + monthNames[atoi(month)-1]
		if !strings.EqualFold(wordBefore(t.s, t.i), "the") {
			words = "the " + words
		}
	}
	if year != "" {
		words += ", " + t.yearOrNumber(year)
	}
	t.say(words, end)
	t.dateEnd = end
}

func (t *tidier) yearOrNumber(digits string) string {
	if isYear(digits) {
		return t.year(digits)
	}
	return t.cardinal(digits)
}

// dayOfMonth reads the 5 in "5 March" as "the fifth of".
func (t *tidier) dayOfMonth(n amount) string {
	word, end := t.wordAfterSpace(n.end)
	if len(n.whole) > 2 || !validDay("1", n.whole) || monthOf(word) == "" || word == "May" && !followsDate(t.s[end:]) {
		return ""
	}
	words := t.ordinal(n.whole) + " of"
	if strings.EqualFold(wordBefore(t.s, t.i), "the") {
		return words
	}
	return "the " + words
}

// followsDate tells "5 May 2024" and "on 5 May." from "5 May have left".
func followsDate(rest string) bool {
	rest = strings.TrimLeft(rest, " ")
	return rest == "" || !isASCIILetter(rest[0])
}

// season reads "2023/24" and "2008-09" as two years.
func (t *tidier) season() bool {
	m := reSeason.FindStringSubmatch(t.s[t.i:])
	if m == nil || !isYear(m[1]) || m[1] < "1800" {
		return false
	}
	next, end := strconv.Itoa(atoi(m[1])+1), t.i+len(m[0])
	if m[3] != next && m[3] != next[2:] || strings.IndexByte("-/.", t.at(end)) >= 0 && isDigit(t.at(end+1)) {
		return false
	}
	second := t.year(next)
	if len(m[3]) == 2 && m[3][0] != '0' {
		second = t.cardinal(m[3])
	}
	if m[2] != "/" {
		second = "to " + second
	}
	t.say(t.year(m[1])+" "+second, end)
	return true
}

// duration reads "2h 15m" and "5m 30s", where m does not stand for meters.
func (t *tidier) duration() bool {
	m := reDuration.FindStringSubmatch(t.s[t.i:])
	if m == nil || m[1] == "" && m[3] == "" {
		return false
	}
	end := t.afterStop(t.i + len(m[0]))
	single := t.describes(end)
	var words []string
	for i, unit := range []string{"h", "min", "s"} {
		if m[i+1] != "" {
			n := scanNumber(m[i+1], 0)
			n.grouped = true // 05 is five here
			words = append(words, t.words(n), units[unit].name(n.isOne() || single))
		}
	}
	t.say(strings.Join(words, " "), end)
	t.rangeAfter()
	return true
}

func (t *tidier) clock() bool {
	rest := t.s[t.i:]
	if t.verse(rest) {
		return true
	}
	if m := reRaceTime.FindStringSubmatch(rest); m != nil {
		t.raceTime(m[1], amount{whole: m[2], frac: m[3], grouped: true}, t.i+len(m[0]))
		return true
	}
	m := reClock.FindStringSubmatch(rest)
	if m == nil || atoi(m[1]) > 24 || m[2] > "59" || m[3] > "59" || !endsNumber(t.at(t.i+len(m[0]))) {
		return t.ratio(rest)
	}
	t.sayTime(atoi(m[1]), m[2], m[3], t.i+len(m[0]))
	return true
}

// dottedTime reads the British "5.30pm" and "5.30-6.30pm".
func (t *tidier) dottedTime() bool {
	m := reDottedTime.FindStringSubmatch(t.s[t.i:])
	if m == nil || atoi(m[1]) < 1 || atoi(m[1]) > 24 {
		return false
	}
	t.sayTime(atoi(m[1]), m[2], "", t.i+len(m[1])+len(".30"))
	return true
}

func (t *tidier) sayTime(hour int, minute, second string, end int) {
	if second == "00" {
		second = ""
	}
	spoken, afterHalf := meridiem(t, end)
	words := t.belowThousand(hour)
	switch {
	case minute == "00" && spoken != "", minute == "00" && second != "":
	case minute == "00" && hour == 0:
		words = "midnight"
	case minute == "00" && hour <= 12:
		words += " o'clock"
	case minute == "00":
		words += " hundred"
	case minute[0] == '0':
		words += " oh " + t.grouped(minute)
	default:
		words += " " + t.grouped(minute)
	}
	if second != "" {
		words += " and " + t.grouped(second) + " seconds"
	}
	t.say(words+spoken, afterHalf)
	t.rangeAfter()
}

var (
	reVerse       = regexp.MustCompile(`^(\d{1,3}):([1-9]\d{0,2})\b`)
	reBookNumber  = regexp.MustCompile(`\b(?:[12]|II?|First|Second) \w+$`)
	reScoreBefore = regexp.MustCompile(`(?i)\b(?:scored?|won|wins?|lost|beat|leads?|led)\b`)
	// scriptures are the books that are cited as "John 3:16". Short forms that are
	// names of people too, such as Dan and Tim, are left out.
	scriptures = wordSet(`Genesis Exodus Leviticus Numbers Deuteronomy Joshua Judges Ruth Chronicles Ezra Nehemiah
		Esther Job Psalm Psalms Proverbs Ecclesiastes Solomon Songs Isaiah Jeremiah Lamentations Ezekiel Daniel Hosea Joel Amos
		Obadiah Jonah Micah Nahum Habakkuk Zephaniah Haggai Zechariah Malachi Matthew Mark Luke John Acts Romans Corinthians
		Galatians Ephesians Philippians Colossians Thessalonians Timothy Titus Philemon Hebrews James Peter Jude Revelation
		Gen Exod Lev Deut Ps Prov Eccl Isa Jer Ezek Matt Rom Cor Gal Eph Thess Heb Rev Quran Qur'an Koran Surah Sura`)
)

// verse reads "Psalm 23:4" as "twenty-three four". A range is read on by itself.
func (t *tidier) verse(rest string) bool {
	m := reVerse.FindStringSubmatch(rest)
	if m == nil {
		return false
	}
	end := t.i + len(m[0])
	if _, half := meridiem(t, end); half > end || strings.IndexByte(":.", t.at(end)) >= 0 && isDigit(t.at(end+1)) {
		return false
	}
	before := strings.TrimRight(t.recent(), " .")
	book := wordBefore(before, len(before))
	isScore := len(m[2]) == 1 && (book == "Numbers" || book == "Judges" || reScoreBefore.MatchString(before))
	inBook := scriptures[book] || (book == "Kings" || book == "Samuel") && reBookNumber.MatchString(before)
	if (!inBook || isScore) && !t.continues(t.verseEnd) {
		return false
	}
	t.say(t.cardinal(m[1])+" "+t.cardinal(m[2]), end)
	t.verseEnd = end
	t.rangeAfter()
	return true
}

// raceTime says 3:43.13, which has parts of a second and so is no time of day.
func (t *tidier) raceTime(minutes string, seconds amount, end int) {
	words := t.words(seconds) + " seconds"
	switch m := t.grouped(minutes); m {
	case "zero":
	case "one":
		words = "one minute and " + words
	default:
		words = m + " minutes and " + words
	}
	t.say(words, end)
}

func endsNumber(next byte) bool { return next != ':' && !isDigit(next) }

func (t *tidier) ratio(rest string) bool {
	m := reRatio.FindStringSubmatch(rest)
	if m == nil {
		return false
	}
	t.say(t.words(scanNumber(m[1], 0))+" to", t.i+len(m[0])-1)
	return true
}

// meridiem reads "am", "PM" or "p.m." at j. It returns the words and the
// position after them; that position is j when there is none.
func meridiem(t *tidier, j int) (string, int) {
	k := j
	if t.at(k) == ' ' {
		k++
	}
	half := t.at(k) | 0x20
	if half != 'a' && half != 'p' {
		return "", j
	}
	spoken := " " + strings.ToUpper(string(half)) + "M"
	if t.at(k+1)|0x20 == 'm' && !isWordRune(firstRune(t.s[k+2:])) {
		return spoken, k + 2
	}
	if t.at(k+1) == '.' && t.at(k+2)|0x20 == 'm' && !isWordRune(firstRune(t.s[k+3:])) {
		return spoken, t.afterStop(k + 3)
	}
	return "", j
}

// ---- phone numbers, codes, versions, fractions -----------------------------

type digitGroup struct {
	digits string
	sep    string // what stood before it
	end    int
}

// digitGroups reads groups of digits split by the marks used in phone numbers.
func digitGroups(s string, i int) []digitGroup {
	var out []digitGroup
	for len(out) < 8 {
		from := i
		for i < len(s) && i-from < 3 && strings.IndexByte("+ -.()", s[i]) >= 0 {
			i++
		}
		end := digitsEnd(s, i)
		if end == i {
			break
		}
		out = append(out, digitGroup{digits: s[i:end], sep: s[from:i], end: end})
		i = end
	}
	return out
}

// phone says phone numbers, card numbers and codes such as 123-45-6789 digit
// by digit.
func (t *tidier) phone() bool {
	groups := digitGroups(t.s, t.i)
	n := 0
	if len(groups) >= 2 {
		n = t.phoneGroups(groups)
	}
	if n == 0 || isWordRune(firstRune(t.s[groups[n-1].end:])) {
		return false
	}
	say := spellDigits
	if isScore(groups[:n]) && !digitCodes[strings.ToLower(wordBefore(t.s, t.i))] {
		say = t.cardinal
	}
	words := make([]string, n)
	for i, g := range groups[:n] {
		words[i] = say(g.digits)
	}
	said := strings.Join(words, ", ")
	if strings.HasPrefix(groups[0].sep, "+") {
		said = "plus " + said
	}
	t.say(said, groups[n-1].end)
	return true
}

var reVanity = regexp.MustCompile(`^1-(8\d\d)-[A-Za-z]`)

// vanityNumber reads the digits of 1-800-FLOWERS and leaves the word to be read
// next.
func (t *tidier) vanityNumber() bool {
	m := reVanity.FindStringSubmatch(t.s[t.i:])
	if m == nil {
		return false
	}
	t.say("one, "+spellDigits(m[1]), t.i+len("1-800"))
	t.copyAs(", ", t.i+1)
	return true
}

func areYears(groups []digitGroup) bool {
	for _, g := range groups {
		if !isYear(g.digits) || g.digits < "1800" {
			return false
		}
	}
	return true
}

// isScore spots short numbers such as a 12-4-1 record.
func isScore(groups []digitGroup) bool {
	for _, g := range groups {
		if len(g.digits) > 2 || g.digits[0] == '0' || strings.HasPrefix(g.sep, "+") {
			return false
		}
	}
	return true
}

// phoneGroups returns how many of the groups form one phone number or code.
func (t *tidier) phoneGroups(groups []digitGroup) int {
	if strings.HasPrefix(groups[0].sep, "+") {
		return internationalGroups(groups)
	}
	asked := func() bool { return phoneWords.MatchString(t.recent()) }
	bracket := strings.Contains(groups[0].sep, "(")
	if bracket && !strings.Contains(groups[1].sep, ")") {
		return 0
	}
	sep := groups[1].sep
	marked := sep != " "
	switch {
	case hasShape(groups, 1, 3, 3, 4) && groups[0].digits == "1" && (marked || asked()):
		return 4
	case hasShape(groups, 3, 3, 4) && (marked || asked()):
		return 3
	case hasShape(groups, 3, 4) && (sep == "-" || sep == " ") && asked():
		return 2
	case hasShape(groups, 4, 4, 4, 4) && (sep == " " || sep == "-") && !areYears(groups[:4]):
		return 4
	case len(groups[0].digits) > 1 && groups[0].digits[0] == '0' && (sep == " " || sep == "-" || bracket):
		if n, total := takeDigits(groups, 11); total >= 9 && n >= 2 {
			return n
		}
	}
	if bracket {
		return 0
	}
	n := 1
	for n < len(groups) && groups[n].sep == "-" {
		n++
	}
	if n >= 3 {
		return n
	}
	return 0
}

var phoneWords = regexp.MustCompile(`(?i)\b(?:call|phone|tel|telephone|dial|text|fax|mobile|cell|ring|number|sms|whatsapp|at)\b`)

func internationalGroups(groups []digitGroup) int {
	limit := 15
	if strings.HasPrefix(groups[0].digits, "1") {
		limit = 11
	}
	n, total := takeDigits(groups, limit)
	if total < 8 {
		return 0
	}
	return n
}

// takeDigits counts the groups that fit into limit digits.
func takeDigits(groups []digitGroup, limit int) (n, total int) {
	for _, g := range groups {
		if total+len(g.digits) > limit {
			break
		}
		total += len(g.digits)
		n++
	}
	return n, total
}

func hasShape(groups []digitGroup, lengths ...int) bool {
	if len(groups) < len(lengths) {
		return false
	}
	for i, n := range lengths {
		if len(groups[i].digits) != n {
			return false
		}
	}
	return true
}

// dotted says versions ("1.2.3") and network addresses.
func (t *tidier) dotted() bool {
	groups := digitGroups(t.s, t.i)
	n := 1
	for n < len(groups) && groups[n].sep == "." {
		n++
	}
	if n < 3 {
		return false
	}
	join := " point "
	if n == 4 {
		join = " dot "
	}
	words := make([]string, n)
	for i, g := range groups[:n] {
		words[i] = t.cardinal(g.digits)
	}
	t.say(strings.Join(words, join), groups[n-1].end)
	return true
}

var reVersionBefore = regexp.MustCompile(`\b(?:Windows|iOS|macOS|Android|Python|Java|PHP|Ruby|Bluetooth|USB|PCIe|HTTP|TLS|SSL|GPT|[Vv]ersions?)[ -]$`)

// rating reads "8.5/10". The number behind the slash must be the end of a usual
// scale, because "2.7/3" is more often about versions.
func (t *tidier) rating() bool {
	m := reRating.FindStringSubmatch(t.s[t.i:])
	if m == nil || len(m[2]) > 3 || reVersionBefore.MatchString(t.recent()) {
		return false
	}
	score, best, end := scanNumber(m[1], 0), atoi(m[2]), t.i+len(m[0])
	_, u, _ := unitAt(t.s, end)
	usual := best >= 4 && best <= 7 || best == 10 || best == 20 || best == 100
	if !usual || u != nil || len(score.whole) > 3 || atoi(score.whole) >= best || strings.IndexByte("/.", t.at(end)) >= 0 && isDigit(t.at(end+1)) {
		return false
	}
	t.say(t.words(score)+" out of "+t.cardinal(m[2]), end)
	return true
}

var (
	reStars     = regexp.MustCompile(`^ stars?\b`)
	reMusicTime = regexp.MustCompile(`^(?:[2-9]|1[0-9])/(?:2|4|8|16) time\b`)
)

func (t *tidier) fraction() bool {
	m := reFraction.FindStringSubmatch(t.s[t.i:])
	if m == nil || t.at(t.i+len(m[0])) == '/' {
		return false
	}
	words, end := "", t.i+len(m[0])
	a, b := scanNumber(m[1], 0), scanNumber(m[2], 0)
	small := len(m[1]) <= 3 && len(m[2]) <= 3 && atoi(m[2]) > 0
	switch {
	case m[0] == "24/7", m[0] == "9/11", m[0] == "20/20", small && atoi(m[1])+atoi(m[2]) == 100, reMusicTime.MatchString(t.s[t.i:]):
		words = t.words(a) + " " + t.words(b)
	case m[3] != "", small && isFraction(atoi(m[1]), atoi(m[2])) && !reStars.MatchString(t.s[end:]):
		words = t.fractionWords(m[1], m[2])
		if t.unit(words, amount{whole: "1", end: end}) {
			return true
		}
	case small && atoi(m[1]) <= atoi(m[2]):
		words = t.words(a) + " out of " + t.words(b)
	default:
		words = t.words(a) + " over " + t.words(b)
	}
	t.say(words, end)
	if small {
		t.rangeAfter()
	}
	return true
}

func isFraction(a, b int) bool {
	if a == 0 || a >= b {
		return false
	}
	switch b {
	case 2, 3, 4, 5, 6, 8, 16, 32, 64:
		return true
	}
	return a == 1
}

func (t *tidier) fractionWords(a, b string) string {
	part := t.ordinal(b)
	switch atoi(b) {
	case 2:
		part = "half"
	case 4:
		part = "quarter"
	}
	if atoi(a) != 1 {
		part = strings.Replace(part+"s", "halfs", "halves", 1)
	}
	return t.cardinal(a) + " " + part
}

// ---- units -----------------------------------------------------------------

// magnitude reads a letter that stands for a power of ten, as in "10k".
func magnitude(s string, j int) (end int, word string) {
	stop := wordEnd(s, j)
	switch s[j:stop] {
	case "k":
		word = "thousand"
	case "M":
		word = "million"
	case "bn":
		word = "billion"
	case "tn":
		word = "trillion"
	default:
		return j, ""
	}
	if isWordRune(firstRune(s[stop:])) || firstByte(s[stop:]) == '/' {
		return j, ""
	}
	return stop, word
}

var (
	reOwnedBy   = regexp.MustCompile(`(?i)\b(?:(?:made|sold|produced|manufactured|invented|developed|supplied|owned) by|works? (?:at|for)|worked (?:at|for)|such as|like|company|giant|brand) $`)
	reOfCompany = regexp.MustCompile(`^ (?:(?:is|was|has|says|said|makes|made|announced|invented) |(?:Company|Corp|Co|Command|Scotch|Post-it|tape|product|stock|adhesive|glue|film|` +
		`filter|respirator|sandpaper|sticker|logo|brand|plant|factory|spokes(?:man|woman|person))\b)`)
)

// isCompany tells 3M, which makes tape, from "3M users". end is behind the M.
func (t *tidier) isCompany(n amount, end int) bool {
	return n.whole+n.frac == "3" && t.at(n.end) == 'M' && t.amountStart() == t.i &&
		(reOwnedBy.MatchString(t.recent()) || reOfCompany.MatchString(t.s[end:]))
}

// unit says number words with the unit that follows, such as "km" or "%".
func (t *tidier) unit(words string, n amount) bool {
	rest := t.s[n.end:]
	if m := reTimes.FindString(rest); m != "" && n.whole != "0" { // 1920x1080, but not 0x41
		t.goOn(words+" by", n.end+len(m)-1)
		return true
	}
	if reFold.MatchString(rest) { // 10x faster
		t.say(words+" times", n.end+1)
		return true
	}
	if end, code := t.currencyAfter(n.end); code != nil {
		if single := t.describes(end); n.frac != "" {
			words = t.price(n, "", code, single)
		} else {
			words += " " + code.name(n.isOne() || single)
		}
		t.say(words, end)
		t.per()
		return true
	}
	if t.inches(words, n) {
		return true
	}
	end, u, hyphen := unitAt(t.s, n.end)
	switch u {
	case nil:
		return false
	case units["W"]:
		if reStreetAhead.MatchString(t.s[end:]) {
			return false
		}
	case units["s"]:
		if wordBefore(t.s, t.i) == "iPhone" {
			return false
		}
	case units["pt"]:
		if len(n.whole) == 1 && n.whole < "6" { // more likely pints
			return false
		}
	}
	single := n.isOne() || hyphen || t.describes(t.afterStop(end)) || u == units["s"] && reSecondsAfter.MatchString(rest)
	t.say(words+" "+u.name(single), t.afterStop(end))
	t.per()
	if m := reRange.FindString(t.s[t.i:]); m != "" { // 5km-10km, but not 6 ft-2 in
		if _, second, _ := unitAt(t.s, scanNumber(t.s, t.i+len(m)-1).end); second == u {
			t.rangeAfter()
		}
	}
	return true
}

var (
	reInchesAhead = regexp.MustCompile(`^(?:,| and| or| to| by) \d+(?:\.\d+)?"`)
	reDimension   = regexp.MustCompile(`^ (?:wide|long|tall|high|deep|thick|square|diagonal)`)
)

// inches reads `a 27" monitor` and `8.5" x 11"`. The mark may also end a
// quotation, which can have begun in the sentence before, so something behind it
// has to speak for inches. "Python 3.12" and "Chapter 27" are names.
func (t *tidier) inches(words string, n amount) bool {
	end := n.end + 1
	if t.at(n.end) != '"' || len(n.whole) > 3 || t.inQuotes() {
		return false
	}
	word, _ := t.wordAfterSpace(end)
	noun := word != "" && word[0] >= 'a' && !afterQuotation[word]
	by, to := reTimes.FindString(t.s[end:]), reRange.FindString(t.s[end:])
	inchesBefore := t.inchEnd > 0 && t.i-t.inchEnd <= len(" and ")
	before := wordBefore(t.s, t.i)
	named := isName(before) && strings.TrimSpace(t.s[:t.i]) != before
	if by+to == "" && !inchesBefore && !reInchesAhead.MatchString(t.s[end:]) && (named || !noun) {
		return false
	}
	t.quotes--
	t.inchEnd = end
	size := by == "" && noun && !reDimension.MatchString(t.s[end:])
	words += " " + units["in"].name(n.isOne() || size)
	switch {
	case by != "":
		t.goOn(words+" by", end+len(by)-1)
	case to != "":
		t.goOn(words+" to", end+len(to)-1)
	default:
		t.say(words, end)
	}
	return true
}

// afterQuotation are words that go on behind the end of a quotation.
var afterQuotation = wordSet(`a about after again against all also always am an and are as asked at be because been before being but by came
	can come could did do does during even every for from gave get go goes had has have he her here him his how i if in instead
	into is it its just last later like made make makes may me means might more most must my near never next no nor not now of
	off on once only or our out over read replied right said saw says she should since so some still such than that the their
	them then there these they this those through till to today together tomorrow too toward towards under until up us was
	we were what when where which while who whole whose why will with within without would yesterday yet you your`)

// inQuotes reports whether a quotation is open at the reading position.
func (t *tidier) inQuotes() bool {
	t.quotes += strings.Count(t.s[t.quotesTo:t.i], `"`)
	t.quotesTo = t.i
	return t.quotes%2 != 0
}

// describes reports whether the amount up to end belongs to a noun after it:
// "a 5 km run", "the $20 ticket". After "the", nearly any word can follow an
// amount that stands for itself, as in "the $20 today", so the noun must be known.
func (t *tidier) describes(end int) bool {
	switch before := wordBefore(t.s, t.amountStart()); strings.ToLower(before) {
	case "a", "an":
		return t.at(end) == ' ' && isASCIILetter(t.at(end+1))
	case "the", "this", "his", "its", "their", "my", "our", "your":
		word, _ := t.wordAfterSpace(end)
		return measured[word] || measured[strings.TrimSuffix(word, "s")]
	}
	return false
}

// measured are things that an amount often describes.
var measured = wordSet(`acquisition adapter bag bar barrier battery bill bonus book bottle bowl box break bridge budget bulb cable camera
	can cap car card charge charger climb clip coin commute contract cord coupon course credit cut dash deal debt delay deposit
	dinner discount disk display distance donation dose drive engine fee fence fight file fine flight fund game gap gift goal grant
	hike home hose house increase inheritance investment jackpot jar journey jug kettlebell lamp laptop lawsuit lens limit line loan
	loop loss lunch mark marathon market mansion meal meeting menu minimum maximum model module monitor motor movie note offer
	pack package panel parcel path payment payout phone pipe plan plate pledge pool prize problem product profit program
	programme project purchase question race radius raise range rebate refund relay resistor reward ride road rod rope route run
	salary sale screen sensor session settlement shoe speaker sprint stake steak stick stretch subscription suit surplus swim tablet
	tank target tax threshold ticket timer tip tour track trail trek trial trip tunnel upgrade version video voucher wage wait
	walk wall watch weight window wine wire workout zone`)

var (
	reTimes = regexp.MustCompile(`^(?: ?x ?|×)\d`)
	reFold  = regexp.MustCompile(`^x\b`)
	// reStreetAhead finds the street in "45 W. 34th St." and "120 W Main St".
	reStreetAhead = regexp.MustCompile(`^\.? (?:\d+(?:st|nd|rd|th)|(?:[A-Z][a-z]+ )+(?:St|Ave|Rd|Blvd|Dr|Street|Avenue|Road|Boulevard|Drive))\b`)
)

// per says the slash in "$5/kg" and "100 ml/day".
func (t *tidier) per() {
	if t.at(t.i) != '/' || !isASCIILetter(t.at(t.i+1)) {
		return
	}
	t.i++
	t.perWord()
}

// perWord says "per" and the unit at the reading position.
func (t *tidier) perWord() {
	from := t.i
	if t.at(from) == ' ' {
		from++
	}
	end := wordEnd(t.s, from)
	word := t.s[from:end]
	if u := units[word]; u != nil {
		word = u.one
	}
	t.say("per "+word, end)
}

type unitName struct{ one, many string }

func (u *unitName) name(single bool) string {
	if single {
		return u.one
	}
	return u.many
}

// unitAt finds a unit at j, directly after a number, a space or a hyphen.
func unitAt(s string, j int) (end int, u *unitName, hyphen bool) {
	k := j
	spaced := false
	if k < len(s) && (s[k] == ' ' || s[k] == '-') {
		spaced, hyphen = s[k] == ' ', s[k] == '-'
		k++
	}
	end = k
	for end < len(s) {
		r, n := utf8.DecodeRuneInString(s[end:])
		if !isWordRune(r) && !strings.ContainsRune("°/%‰", r) {
			break
		}
		end += n
	}
	if m := reTwoWordUnit.FindString(s[k:]); m != "" {
		end = k + len(m)
		return end, units[withoutStops.Replace(m)], hyphen
	}
	if u = findUnit(s[k:end]); u == nil { // "ml/day", "%/year"
		if slash := strings.IndexByte(s[k:end], '/'); slash > 0 {
			end = k + slash
			u = findUnit(s[k:end])
		}
	}
	if u == nil || (spaced || hyphen) && s[k:end] == "in" && firstByte(s[end:]) != '.' { // "5 in the morning"
		return j, nil, false
	}
	return end, u, hyphen
}

var (
	reTwoWordUnit = regexp.MustCompile(`^(?:sq\.? (?:ft|in|mi|yds?|m|km|cm)|cu\.? (?:ft|in|yds?)|fl\.? oz)\b`)
	withoutStops  = strings.NewReplacer(".", "", " ", "")
)

func findUnit(s string) *unitName {
	if len(s) > 8 {
		return nil
	}
	return units[s]
}

// units maps every accepted spelling to its spoken name.
var units = func() map[string]*unitName {
	table := map[string]*unitName{}
	for _, line := range strings.Split(strings.TrimSpace(unitTable), "\n") {
		f := strings.Split(strings.TrimSpace(line), "|")
		u := &unitName{one: f[1], many: f[2]}
		for _, spelling := range strings.Fields(f[0]) {
			table[spelling] = u
		}
	}
	return table
}()

const unitTable = `
%|percent|percent
‰|per thousand|per thousand
°|degree|degrees
°C|degree Celsius|degrees Celsius
°F|degree Fahrenheit|degrees Fahrenheit
km Km KM kms|kilometer|kilometers
m mtr|meter|meters
cm|centimeter|centimeters
mm|millimeter|millimeters
nm|nanometer|nanometers
µm|micrometer|micrometers
mi|mile|miles
ft|foot|feet
in|inch|inches
yd yds|yard|yards
km² km2 sqkm|square kilometer|square kilometers
m² m2 sqm|square meter|square meters
cm² cm2 sqcm|square centimeter|square centimeters
mm² mm2|square millimeter|square millimeters
ft² ft2 sqft|square foot|square feet
mi² mi2 sqmi|square mile|square miles
in² sqin|square inch|square inches
yd² sqyd sqyds|square yard|square yards
m³ m3|cubic meter|cubic meters
cm³ cm3 cc|cubic centimeter|cubic centimeters
ft³ ft3 cuft|cubic foot|cubic feet
in³ cuin|cubic inch|cubic inches
yd³ cuyd cuyds|cubic yard|cubic yards
ha|hectare|hectares
kg Kg KG kgs|kilogram|kilograms
g|gram|grams
mg|milligram|milligrams
µg mcg|microgram|micrograms
lb lbs|pound|pounds
oz|ounce|ounces
floz|fluid ounce|fluid ounces
l L|liter|liters
ml mL|milliliter|milliliters
cl cL|centiliter|centiliters
dl dL|deciliter|deciliters
tsp|teaspoon|teaspoons
tbsp|tablespoon|tablespoons
km/h kph kmh|kilometer per hour|kilometers per hour
mph|mile per hour|miles per hour
mpg|mile per gallon|miles per gallon
m/s|meter per second|meters per second
h hr hrs|hour|hours
min mins|minute|minutes
s sec secs|second|seconds
ms msec|millisecond|milliseconds
µs|microsecond|microseconds
ns|nanosecond|nanoseconds
yr yrs|year|years
mo mos|month|months
gal|gallon|gallons
wk wks|week|weeks
Hz hz|hertz|hertz
kHz khz KHz|kilohertz|kilohertz
MHz Mhz mhz|megahertz|megahertz
GHz Ghz ghz|gigahertz|gigahertz
W|watt|watts
kW KW kw|kilowatt|kilowatts
MW|megawatt|megawatts
GW|gigawatt|gigawatts
Wh|watt hour|watt hours
kWh KWh kwh|kilowatt hour|kilowatt hours
MWh|megawatt hour|megawatt hours
V|volt|volts
mV|millivolt|millivolts
kV|kilovolt|kilovolts
mA|milliamp|milliamps
mAh|milliamp hour|milliamp hours
Ah|amp hour|amp hours
Ω|ohm|ohms
mΩ|milliohm|milliohms
kΩ|kilohm|kilohms
MΩ|megohm|megohms
hp|horsepower|horsepower
rpm RPM|R P M|R P M
bpm BPM|beat per minute|beats per minute
kB KB kb|kilobyte|kilobytes
MB|megabyte|megabytes
GB|gigabyte|gigabytes
TB|terabyte|terabytes
PB|petabyte|petabytes
KiB|kibibyte|kibibytes
MiB|mebibyte|mebibytes
GiB|gibibyte|gibibytes
kbps Kbps|kilobit per second|kilobits per second
Mbps mbps|megabit per second|megabits per second
Gbps gbps|gigabit per second|gigabits per second
MB/s|megabyte per second|megabytes per second
GB/s|gigabyte per second|gigabytes per second
dB db|decibel|decibels
px|pixel|pixels
pt|point|point
pts|point|points
fps FPS|frame per second|frames per second
dpi DPI|dot per inch|dots per inch
kcal|kilocalorie|kilocalories
cal|calorie|calories
kJ|kilojoule|kilojoules
psi PSI|pound per square inch|pounds per square inch
kPa|kilopascal|kilopascals
hPa|hectopascal|hectopascals
`
