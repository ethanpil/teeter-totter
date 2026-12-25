package text

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// number says the number at the reading position, together with what belongs to
// it: a date, a time, a unit, a price.
func (t *tidier) number() {
	if before := t.before(); unicode.IsLetter(before) { // MP3, H2O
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
	if end, scale := magnitude(t.s, n.end); scale != "" {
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
	case n.isYear():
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
		return t.date() || t.fraction()
	case '.':
		return t.date() || t.ratio(t.s[t.i:]) || t.phone() || t.dotted()
	case '-':
		return t.date() || t.phone()
	case ' ', ')', '(':
		return t.phone()
	}
	return false
}

var reDialled = regexp.MustCompile(`(?i)\b(?:call(?:ed|ing|s)?|dial(?:l?ed|l?ing|s)?) $`)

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
	}
	if end+1 < len(s) && s[end] == '.' && isDigit(s[end+1]) {
		stop := digitsEnd(s, end+1)
		n.frac = s[end+1 : stop]
		end = stop
	}
	n.end = end
	return n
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
	if m := reFeetInches.FindStringSubmatch(rest); m != nil && len(n.whole) == 1 && atoi(m[1]) < 12 {
		t.say(t.cardinal(n.whole)+" foot "+t.cardinal(m[1]), n.end+len(m[0]))
		return true
	}
	return false
}

var (
	reOrdinal    = regexp.MustCompile(`^(?i:st|nd|rd|th)\b`)
	rePlural     = regexp.MustCompile(`^'?s\b`)
	reMixed      = regexp.MustCompile(`^[ -](\d{1,2})/(\d{1,3})\b`)
	reFeetInches = regexp.MustCompile(`^'(\d{1,2})(?:"|'')`)
	reRange      = regexp.MustCompile(`^(?:[-–—]| [–—] ?)(\d)`)
	reISODate    = regexp.MustCompile(`^(\d{4})[-/](\d{1,2})[-/](\d{1,2})(?:T(\d\d:\d\d)|\b)`)
	reDate       = regexp.MustCompile(`^(\d{1,2})([-/.])(\d{1,2})[-/.](\d{4}|\d{2})\b`)
	reRaceTime   = regexp.MustCompile(`^(\d{1,2}):([0-5]\d)\.(\d{1,3})\b`)
	reClock      = regexp.MustCompile(`^(\d{1,2}):(\d{2})(?::(\d{2}))?`)
	reRatio      = regexp.MustCompile(`^(\d+(?:\.\d+)?):(\d)`)
	reFraction   = regexp.MustCompile(`^(\d+)/(\d+)\b`)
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
	case ending == "'s", n.isYear(), t.countsThings(n):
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
var roundNumbers = map[string]string{"10": "tens", "100": "hundreds", "1000": "thousands"}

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
	if n := scanNumber(t.s, t.i); n.isYear() {
		first = t.year(n.whole)
	}
	t.say(first+" to", end+len(m)-1)
	return true
}

// rangeAfter says "to" for the dash that joins a time, a decade or a fraction to
// a number.
func (t *tidier) rangeAfter() {
	if m := reRange.FindString(t.s[t.i:]); m != "" {
		t.say("to", t.i+len(m)-1)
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
		if m[2] == "." || !t.american && validDay(day, month) || !validDay(month, day) {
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
	if m == nil || len(m[1]) > 2 || len(m[2]) > 2 {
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
		`foot|feet|yard|mile|acre|hour|minute|second|day|week|month|year|century|point|percent|pill|tablet|dose|serving|tank)(?:e?s)?)\b)`)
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

func (t *tidier) clock() bool {
	rest := t.s[t.i:]
	if m := reRaceTime.FindStringSubmatch(rest); m != nil {
		t.raceTime(m[1], amount{whole: m[2], frac: m[3], grouped: true}, t.i+len(m[0]))
		return true
	}
	m := reClock.FindStringSubmatch(rest)
	if m == nil || atoi(m[1]) > 24 || m[2] > "59" || m[3] > "59" || !endsNumber(t.at(t.i+len(m[0]))) {
		return t.ratio(rest)
	}
	hour, end := atoi(m[1]), t.i+len(m[0])
	if m[3] == "00" {
		m[3] = ""
	}
	spoken, afterHalf := meridiem(t, end)
	words := t.belowThousand(hour)
	switch {
	case m[2] == "00" && spoken != "", m[2] == "00" && m[3] != "":
	case m[2] == "00" && hour == 0:
		words = "midnight"
	case m[2] == "00" && hour <= 12:
		words += " o'clock"
	case m[2] == "00":
		words += " hundred"
	case m[2][0] == '0':
		words += " oh " + t.grouped(m[2])
	default:
		words += " " + t.grouped(m[2])
	}
	if m[3] != "" {
		words += " and " + t.grouped(m[3]) + " seconds"
	}
	t.say(words+spoken, afterHalf)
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
	case hasShape(groups, 4, 4, 4, 4) && (sep == " " || sep == "-"):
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

func (t *tidier) fraction() bool {
	m := reFraction.FindStringSubmatch(t.s[t.i:])
	if m == nil || t.at(t.i+len(m[0])) == '/' {
		return false
	}
	words, end := "", t.i+len(m[0])
	a, b := scanNumber(m[1], 0), scanNumber(m[2], 0)
	small := len(m[1]) <= 3 && len(m[2]) <= 3 && atoi(m[2]) > 0
	switch {
	case m[0] == "24/7", m[0] == "9/11", m[0] == "50/50", m[0] == "20/20":
		words = t.words(a) + " " + t.words(b)
	case small && isFraction(atoi(m[1]), atoi(m[2])):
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

// unit says number words with the unit that follows, such as "km" or "%".
func (t *tidier) unit(words string, n amount) bool {
	rest := t.s[n.end:]
	if m := reTimes.FindString(rest); m != "" && n.whole != "0" { // 1920x1080, but not 0x41
		t.say(words+" by", n.end+len(m)-1)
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
	end, u, hyphen := unitAt(t.s, n.end)
	if u == nil || u == units["W"] && reStreetAhead.MatchString(t.s[end:]) || u == units["s"] && wordBefore(t.s, t.i) == "iPhone" {
		return false
	}
	name := u.many
	if n.isOne() || hyphen || t.describes(t.afterStop(end)) || u == units["s"] && reSecondsAfter.MatchString(rest) {
		name = u.one
	}
	t.say(words+" "+name, t.afterStop(end))
	t.per()
	if m := reRange.FindString(t.s[t.i:]); m != "" { // 5km-10km, but not 6 ft-2 in
		if _, second, _ := unitAt(t.s, scanNumber(t.s, t.i+len(m)-1).end); second == u {
			t.rangeAfter()
		}
	}
	return true
}

// describes reports whether the amount up to end belongs to a noun after it:
// "a 5 km run", "a $20 ticket".
func (t *tidier) describes(end int) bool {
	article := wordBefore(t.s, t.i)
	return (article == "a" || article == "A" || article == "an" || article == "An") &&
		t.at(end) == ' ' && isASCIILetter(t.at(end+1))
}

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
	end := wordEnd(t.s, t.i+1)
	word := t.s[t.i+1 : end]
	if u := units[word]; u != nil {
		word = u.one
	}
	t.say("per "+word, end)
}

type unitName struct{ one, many string }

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
km² km2|square kilometer|square kilometers
m² m2 sqm|square meter|square meters
cm² cm2|square centimeter|square centimeters
mm² mm2|square millimeter|square millimeters
ft² ft2 sqft|square foot|square feet
mi² mi2|square mile|square miles
m³ m3|cubic meter|cubic meters
cm³ cm3 cc|cubic centimeter|cubic centimeters
ha|hectare|hectares
kg Kg KG kgs|kilogram|kilograms
g|gram|grams
mg|milligram|milligrams
µg mcg|microgram|micrograms
lb lbs|pound|pounds
oz|ounce|ounces
l L|liter|liters
ml mL|milliliter|milliliters
cl cL|centiliter|centiliters
dl dL|deciliter|deciliters
tsp|teaspoon|teaspoons
tbsp|tablespoon|tablespoons
km/h kph kmh|kilometer per hour|kilometers per hour
mph|mile per hour|miles per hour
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
fps FPS|frame per second|frames per second
dpi DPI|dot per inch|dots per inch
kcal|kilocalorie|kilocalories
cal|calorie|calories
kJ|kilojoule|kilojoules
psi PSI|pound per square inch|pounds per square inch
kPa|kilopascal|kilopascals
hPa|hectopascal|hectopascals
`
