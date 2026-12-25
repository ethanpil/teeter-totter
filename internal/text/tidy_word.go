package text

import (
	"regexp"
	"strconv"
	"strings"
)

// word copies a word, or says it in full when it is a short form.
func (t *tidier) word() {
	end := wordEnd(t.s, t.i)
	w, next := t.s[t.i:end], t.at(end)
	switch {
	case next == '.' && len(w) == 1:
		t.initials()
		return
	case next == '.' && t.abbreviation(w, end):
		return
	case next == '/' && t.slashed(w, end):
		return
	case isDigit(next) && t.version(w, end):
		return
	case (w == "n" || w == "N") && strings.HasPrefix(t.s[end:], "°"):
		t.say("number", end+len("°"))
		return
	}
	if w[0] >= 'a' {
		if full := bareLower[w]; full != "" {
			t.say(full, end)
			return
		}
		t.copy(end)
		return
	}
	if c, ok := currencyPrefixes[w]; ok && next == '$' && t.money(prefixed(c, dollar), end+1) {
		return
	}
	if c := currencyCodes[w]; c != nil && t.nextIsDigit(end) && t.money(c, end) { // USD 50
		return
	}
	if t.dateWord(w, end) || t.roman(w, end) || t.title(w, end) {
		return
	}
	if len(w) > 1 && w == strings.ToUpper(w) {
		t.capitals(w, end)
		return
	}
	t.copy(end)
}

// bareLower are short forms that need no full stop.
var bareLower = map[string]string{"vs": "versus", "approx": "approximately", "etc": "et cetera", "aka": "also known as"}

// ---- words with a full stop ------------------------------------------------

// abbreviations are always said in full.
var abbreviations = map[string]string{
	"Mr": "Mister", "Mrs": "Missus", "Ms": "Miz", "Messrs": "Messieurs", "Prof": "Professor", "Rev": "Reverend",
	"Jr": "Junior", "Sr": "Senior", "Esq": "Esquire", "Inc": "Incorporated", "Ltd": "Limited", "Corp": "Corporation",
	"Co": "Company", "Bros": "Brothers", "Dept": "Department", "dept": "department", "Univ": "University",
	"Assn": "Association", "Govt": "Government", "govt": "government", "Ave": "Avenue", "Blvd": "Boulevard",
	"Rd": "Road", "Hwy": "Highway", "Pkwy": "Parkway", "Apt": "Apartment", "apt": "apartment",
	"vs": "versus", "etc": "et cetera", "approx": "approximately", "Approx": "Approximately", "incl": "including",
	"excl": "excluding", "misc": "miscellaneous", "esp": "especially", "avg": "average", "appt": "appointment",
	"tel": "telephone", "Tel": "Telephone", "al": "al", "cf": "compare",
	"Mon": "Monday", "Tue": "Tuesday", "Tues": "Tuesday", "Wed": "Wednesday", "Thu": "Thursday", "Thur": "Thursday",
	"Thurs": "Thursday", "Fri": "Friday",
	"Jan": "January", "Feb": "February", "Mar": "March", "Apr": "April", "Jun": "June", "Jul": "July", "Aug": "August",
	"Sep": "September", "Sept": "September", "Oct": "October", "Nov": "November", "Dec": "December",
}

// nameTitles are said in full only before a name.
var nameTitles = map[string]string{
	"Gen": "General", "Col": "Colonel", "Lt": "Lieutenant", "Capt": "Captain", "Cpt": "Captain", "Sgt": "Sergeant",
	"Maj": "Major", "Cpl": "Corporal", "Cmdr": "Commander", "Adm": "Admiral", "Sen": "Senator", "Rep": "Representative",
	"Gov": "Governor", "Pres": "President", "Hon": "Honorable", "Fr": "Father", "Mt": "Mount", "Ft": "Fort",
}

// numberWords are said in full only before a number.
var numberWords = map[string]string{
	"No": "Number", "no": "number", "Nos": "Numbers", "nos": "numbers", "Nr": "Number", "p": "page", "pp": "pages",
	"Vol": "Volume", "vol": "volume", "Vols": "Volumes", "vols": "volumes", "Fig": "Figure", "fig": "figure",
	"Figs": "Figures", "figs": "figures", "Ch": "Chapter", "ch": "chapter", "Sec": "Section", "sec": "section",
	"Art": "Article", "art": "article", "Eq": "Equation", "eq": "equation", "Ref": "Reference", "ref": "reference",
	"Ext": "Extension", "ext": "extension", "Sat": "Saturday", "Sun": "Sunday",
}

func (t *tidier) abbreviation(w string, end int) bool {
	after := end + 1
	full := abbreviations[w]
	switch {
	case weekdays[w] != "" && t.weekdayRange(weekdays[w], after):
		return true
	case full != "":
	case w == "Dr" || w == "St":
		full = t.doctorOrDrive(w, after)
	case w == "Est" || w == "est":
		full = "estimated"
		if m := digitsEnd(t.s, min(after+1, len(t.s))); m == after+5 {
			full = "established"
		}
		if w == "Est" {
			full = "E" + full[1:]
		}
	case w == "Ph" && strings.HasPrefix(t.s[after:], "D"):
		t.say("PhD", t.afterStop(after+1))
		return true
	case t.nextIsUpper(after) && nameTitles[w] != "":
		full = nameTitles[w]
	case t.nextIsDigit(after) && numberWords[w] != "":
		full = numberWords[w]
	default:
		return false
	}
	t.say(full, t.afterStop(end))
	if monthOf(full) != "" {
		t.day()
	}
	return true
}

// beforeSaint are words that stand before "St." in place names.
var beforeSaint = wordSet(`Mount Port Fort Lake Bay East West North South Old Cape Isle`)

// doctorOrDrive tells "Dr. Smith" from "12 Elm Dr." and "St. Paul" from
// "12 Elm St.".
func (t *tidier) doctorOrDrive(w string, after int) string {
	previous := wordBefore(t.s, t.i)
	behindName := previous != "" && isUpper(previous[0]) && !beforeSaint[previous] && !sentenceOpeners[previous] &&
		strings.TrimSpace(t.s[:t.i]) != previous && strings.HasSuffix(t.s[:t.i], " ")
	street := behindName && (w == "St" || !t.nextIsUpper(after)) || !t.nextIsUpper(after) && previous != ""
	switch {
	case w == "Dr" && street:
		return "Drive"
	case w == "Dr":
		return "Doctor"
	case street:
		return "Street"
	}
	return "Saint"
}

// title reads "Mr Smith", without a full stop.
func (t *tidier) title(w string, end int) bool {
	switch w {
	case "Mr", "Mrs", "Ms", "Prof":
	case "Dr":
		if t.nextIsUpper(end) {
			t.say("Doctor", end)
			return true
		}
		return false
	default:
		return false
	}
	t.say(abbreviations[w], end)
	return true
}

var reInitials = regexp.MustCompile(`^(?:[A-Za-z]\. ?)*[A-Za-z]\.(?:[A-Za-z]\b)?`)

var dottedWords = map[string]string{
	"eg": "for example", "ie": "that is", "am": "AM", "pm": "PM", "aka": "also known as", "ps": "PS",
}

// initials reads single letters with full stops: "e.g.", "U.S.", "J. K.".
func (t *tidier) initials() {
	run := reInitials.FindString(t.s[t.i:])
	if i := strings.IndexByte(run, ' '); i > 0 { // "J. K. Rowling" one at a time
		run = run[:i]
	}
	end := t.i + len(run)
	letters := strings.ReplaceAll(run, ".", "")
	if len(letters) == 1 {
		t.singleInitial(end)
		return
	}
	if strings.HasSuffix(run, ".") {
		end = t.afterStop(end - 1)
	}
	if full := dottedWords[strings.ToLower(letters)]; full != "" {
		t.say(full, end)
		return
	}
	t.say(strings.ToUpper(letters), end)
}

func (t *tidier) singleInitial(end int) {
	c, following := t.s[t.i], strings.TrimLeft(t.s[end:], " ")
	if full := numberWords[string(c)]; full != "" && isDigit(firstByte(following)) { // p. 5
		t.say(full, end)
		return
	}
	middle := isUpper(c) && isUpper(firstByte(following)) && !startsSentence(following) // George V. Higgins
	if (!middle || numberedThings[wordBefore(t.s, t.i)]) && t.roman(string(c), end-1) {
		return
	}
	t.copy(end - 1)
	if middle || reStreetAhead.MatchString(t.s[end-1:]) {
		t.i = end
	}
}

// ---- words with a slash or a number ----------------------------------------

func (t *tidier) slashed(w string, end int) bool {
	rest := strings.ToLower(t.s[end+1 : wordEnd(t.s, end+1)])
	switch pair := strings.ToLower(w) + "/" + rest; {
	case pair == "w/o":
		t.say("without", end+2)
	case pair == "w/":
		t.say("with", end+1)
	case pair == "c/o":
		t.say("care of", end+2)
	case pair == "n/a":
		t.say("not applicable", end+2)
	default:
		return false
	}
	return true
}

var reVersion = regexp.MustCompile(`^\d+(?:\.\d+)*`)

// version reads "v2" and "V1.4".
func (t *tidier) version(w string, end int) bool {
	if w != "v" && w != "V" || end-t.i != 1 {
		return false
	}
	digits := reVersion.FindString(t.s[end:])
	if w == "V" && !strings.Contains(digits, ".") { // a V8 engine
		return false
	}
	parts := strings.Split(digits, ".")
	for i, p := range parts {
		parts[i] = t.cardinal(p)
	}
	said := strings.Join(parts, " point ")
	if !strings.EqualFold(wordBefore(t.s, t.i), "version") {
		said = "version " + said
	}
	t.say(said, end+len(digits))
	return true
}

// ---- months and days -------------------------------------------------------

var monthNames = strings.Fields("January February March April May June July August September October November December")

var weekdays = map[string]string{
	"Mon": "Monday", "Tue": "Tuesday", "Tues": "Tuesday", "Wed": "Wednesday", "Thu": "Thursday", "Thur": "Thursday",
	"Thurs": "Thursday", "Fri": "Friday", "Sat": "Saturday", "Sun": "Sunday",
}

// monthOf returns the full name for "Sept" or "September", or "".
func monthOf(w string) string {
	if len(w) < 3 {
		return ""
	}
	for _, m := range monthNames {
		if w == m || w == m[:3] || w == "Sept" && m == "September" {
			return m
		}
	}
	return ""
}

var (
	reDayAfterMonth = regexp.MustCompile(`^ (\d{1,2})(?:st|nd|rd|th)?(?:[^\w:/.%$€£]|\.(?:\D|$)|$)`)
	reYearAfter     = regexp.MustCompile(`^ \d{4}\b`)
	reDayRange      = regexp.MustCompile(`^ ?[-–—] ?(\d{1,2})\b`)
	reWeekdayRange  = regexp.MustCompile(`^( ?[-–—] ?|/)([A-Z][a-z]{2,4})\b`)
	reDateAhead     = regexp.MustCompile(`^,? (?:\d|(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec))`)
)

// dateWord reads month names with their day, and short names of days.
func (t *tidier) dateWord(w string, end int) bool {
	if month := monthOf(w); month != "" {
		rest := t.s[end:]
		dated := reDayAfterMonth.MatchString(rest) || reYearAfter.MatchString(rest)
		if !dated && w != "Sept" && !isDigit(byte(lastRune(strings.TrimRight(t.s[:t.i], " ")))) {
			return false
		}
		t.say(month, end)
		t.day()
		return true
	}
	day := weekdays[w]
	if day == "" {
		return false
	}
	if t.weekdayRange(day, end) {
		return true
	}
	if !reDateAhead.MatchString(t.s[end:]) {
		return false
	}
	t.say(day, end)
	return true
}

// weekdayRange reads "Mon-Fri" and "Sat./Sun.".
func (t *tidier) weekdayRange(day string, end int) bool {
	m := reWeekdayRange.FindStringSubmatch(t.s[end:])
	if m == nil || weekdays[m[2]] == "" {
		return false
	}
	join := " to "
	if m[1] == "/" {
		join = " or "
	}
	t.say(day+join+weekdays[m[2]], t.afterStop(end+len(m[1])+len(m[2])))
	return true
}

// day reads the number after a month: "5", "5th" or "5-10".
func (t *tidier) day() {
	m := reDayAfterMonth.FindStringSubmatch(t.s[t.i:])
	if m == nil || !validDay("1", m[1]) {
		return
	}
	end := t.i + 1 + len(m[1])
	if r := reOrdinal.FindString(t.s[end:]); r != "" {
		end += len(r)
	}
	words := " " + t.ordinal(m[1])
	if r := reDayRange.FindStringSubmatch(t.s[end:]); r != nil && validDay("1", r[1]) {
		words += " to " + t.ordinal(r[1])
		end += len(r[0])
	}
	t.say(words, end)
}

// ---- Roman numerals --------------------------------------------------------

// romanValue reads a Roman numeral as digits, or returns "".
func romanValue(w string) string {
	if len(w) > 8 || strings.Trim(w, "IVXLC") != "" {
		return ""
	}
	letters := map[byte]int{'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100}
	total := 0
	for i := range len(w) {
		v := letters[w[i]]
		if i+1 < len(w) && letters[w[i+1]] > v {
			v = -v
		}
		total += v
	}
	if total <= 0 || total >= 400 || romanNumeral(total) != w { // IIII, VX
		return ""
	}
	return strconv.Itoa(total)
}

func romanNumeral(n int) string {
	var b strings.Builder
	for _, step := range []struct {
		value int
		text  string
	}{{100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}} {
		for ; n >= step.value; n -= step.value {
			b.WriteString(step.text)
		}
	}
	return b.String()
}

var numberedThings = wordSet(`Chapter Section Part Volume Vol Book Act Scene Phase Appendix War Type Class Figure Table
	Step Stage Level Article Title Bowl Mark Psalm Canto Grade Tier Season Episode Round Apollo Schedule Annex Unit
	chapter section part volume book act scene phase appendix type class figure table step stage level article season
	episode round grade tier`)

var regnalNames = wordSet(`Henry Louis Elizabeth George Charles William Edward James Richard John Paul Pius Benedict Leo
	Gregory Innocent Clement Urban Alexander Napoleon Frederick Philip Peter Catherine Nicholas Ramesses Ramses Ptolemy
	Xerxes Darius Constantine Otto Ivan Mary Robert David Malcolm Felipe Juan Carlos Alfonso Carl Gustav Christian Harald
	Haakon Olav Ferdinand Francis Leopold Victor Emmanuel Umberto Wilhelm Friedrich Heinrich Thutmose Amenhotep Cleopatra
	Boniface Celestine Sixtus Stephen Julius Adrian Martin Eugene Margaret Isabella Edgar Mehmed Murad Selim Mithridates`)

var rulers = wordSet(`King Queen Pope Emperor Empress Tsar Czar Kaiser Prince Princess Duke Sultan Pharaoh Saint`)

// countedInTens are numbered things where X is ten. Elsewhere, as in "Type X",
// it is more often the letter.
var countedInTens = wordSet(`Chapter Volume Vol Book Act Scene Article Title Part Bowl Mark Psalm Canto Tier Apollo
	chapter volume book act scene article part tier`)

// numeralNouns make the "I" before them a number even after a small letter.
var numeralNouns = wordSet(`cancer clinical diabetes error errors studies study trauma trial trials`)

// afterNumeral are words that follow "Part I" but not the word "I".
var afterNumeral = wordSet(`of is was and or to in on begins starts ends covers has with from at as by the`)

// roman reads "Chapter IV" as four and "Henry VIII" as the eighth. A lone "I"
// is nearly always the word, so it needs more proof.
func (t *tidier) roman(w string, end int) bool {
	value := romanValue(w)
	if value == "" || strings.Trim(w, "CL") == "" || t.i == 0 || t.at(t.i-1) != ' ' { // Appendix C
		return false
	}
	previous := wordBefore(t.s, t.i)
	beforeThat := ""
	if previous != "" {
		beforeThat = wordBefore(t.s, strings.LastIndex(t.s[:t.i], previous))
	}
	following := strings.TrimLeft(t.s[end:], " ")
	next := following[:wordEnd(following, 0)]
	number := func() { t.say(t.cardinal(value), end) }
	switch {
	case numberedThings[previous]:
		if !isPartNumber(w, previous, following) && beforeThat+previous != "WorldWar" {
			return false
		}
		number()
	case w == "IV" && isDrip(previous, next):
		return false
	case regnalNames[previous] && w != "X" && (len(w) > 1 || rulers[beforeThat] || next == "" || next == "of" || w == "V" && !isUpper(next[0])),
		len(w) > 1 && isGeneration(w) && regnalNames[beforeThat] && isName(previous): // John Smith III
		t.say("the "+t.ordinal(value), end)
	case len(w) > 1 && isGeneration(w) && isName(previous): // Rocky II
		number()
	default:
		return false
	}
	return true
}

// isPartNumber decides whether w counts the thing before it, as in "Part V".
// Single letters may be just that.
func isPartNumber(w, thing, following string) bool {
	switch w {
	case "I":
		next := following[:wordEnd(following, 0)]
		return numeralNouns[next] || nothingAfter(following) || isUpper(thing[0]) && (next == "" || afterNumeral[next])
	case "V":
		return !strings.EqualFold(thing, "appendix")
	case "X":
		return countedInTens[thing]
	}
	return true
}

var (
	beforeDrip = wordSet(`Start Started Restart Stop Begin Continue Discontinue Give Insert Place Replace Remove Connect
		Disconnect Check Hang Flush Change Administer Prepare Use New During Through Via Per Any Until Since`)
	afterDrip = wordSet(`access antibiotics bag bags catheter contrast drip drips drug drugs fluid fluids infusion infusions
		iron line lines medication medications needle pole pump pumps push sedation site therapy treatment tube`)
)

// isDrip reports an IV in a vein, rather than the four in "Rocky IV".
func isDrip(previous, next string) bool {
	return sentenceOpeners[previous] || beforeDrip[previous] || strings.HasSuffix(previous, "'s") || afterDrip[strings.ToLower(next)]
}

// isGeneration leaves out numerals that could be ordinary letters, such as CC.
func isGeneration(w string) bool { return strings.Trim(w, "IVX") == "" && w != "XX" && w != "VI" }

func isName(w string) bool { return w != "" && isUpper(w[0]) && w != strings.ToUpper(w) }

func nothingAfter(s string) bool { return strings.Trim(s, " \"')") == "" }

// ---- capitals --------------------------------------------------------------

// capitals writes shouted words in lower case, because models tend to spell
// words in capitals letter by letter. Real letter words such as FBI stay.
func (t *tidier) capitals(w string, end int) {
	if t.i >= t.shout {
		if stop, words := shoutedRun(t.s, t.i); words >= 3 || words == 2 && len(w) > 3 {
			t.shout = stop
		}
	}
	if !readAsWord(w, t.i < t.shout) {
		t.copy(end)
		return
	}
	lower := strings.ToLower(w)
	if t.last == 0 || strings.HasPrefix(lower, "i'") {
		lower = w[:1] + lower[1:]
	}
	t.say(lower, end)
}

// shortWords are the words of two and three letters that are common enough to
// be sure they are not letter words. The word list also knows "ac" and "ip".
var shortWords = wordSet(`am an as at be by do go he hi if in is it me my no of oh on or so to up us we all and any are
	ask bad bad big boy but buy can car cat cut day did dog end far few for fun get got had has her him his hot how its
	job let lot low man may men new not now off old one our out own pay put red run sad saw say see she sit six son sun
	ten the too top try two use war was way who why win won yes yet you`)

// readAsWord decides whether a word in capitals is an ordinary word.
func readAsWord(w string, shouted bool) bool {
	lower := strings.ToLower(w)
	switch {
	case strings.Contains(w, "'"):
		return isEnglishWord(lower)
	case len(w) < 4:
		return shouted && shortWords[lower]
	}
	return isEnglishWord(lower)
}

// shoutedRun measures words in capitals that follow each other from i.
func shoutedRun(s string, i int) (end, words int) {
	for i < len(s) && s[i] != '/' {
		stop := wordEnd(s, i)
		if stop == i {
			i++
			continue
		}
		w := s[i:stop]
		if w != strings.ToUpper(w) {
			break
		}
		if len(w) > 1 {
			words++
		}
		end, i = stop, stop
	}
	return end, words
}
