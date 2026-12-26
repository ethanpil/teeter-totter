package numbers

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	fullDatePattern  = regexp.MustCompile(`^(\d{1,2})([./-])(\d{1,2})([./-])(\d{4}|\d{2})`)
	isoDatePattern   = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})`)
	shortDatePattern = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})`)
	dottedDate       = regexp.MustCompile(`^(\d{1,2})\. ?(\d{1,2})\.`)
	timePattern      = regexp.MustCompile(`^(\d{1,2})([:.])(\d{2})(?::(\d{2}))?`)

	// nextDay follows a day that shares its month with another one: "1. bis 3. Mai".
	nextDay = regexp.MustCompile(`^(?: ?[-–/,] ?| (?:bis(?: zum)?|und|oder|au|et(?: le)?|al|all'|e|e il|a|y|t/m|tot|en) ?)\d{1,2}(\.?)`)

	// timeAfterDate stands behind a date and not a fraction: "il 2/3 di sera", "el
	// 3/4 de las 10 a las 12", "1/2 de 2024".
	timeAfterDate = regexp.MustCompile(`^ \pL+ (?:las? )?(?:\d|sera\b|notte\b|mattina\b|pomeriggio\b|tarde\b|noche\b|noite\b|manhã|mañana|madrugada\b|pr[oó]xim|prossim)`)

	// entryAfterTime follows a time at the start of a line, as in a timetable:
	// "9.30 Frühstück", but not "3.14 ist".
	entryAfterTime = regexp.MustCompile(`^(?: ?[:–—-]| \p{Lu})`)

	monthNumber = regexp.MustCompile(`^\d{1,2}\.`)

	// timeRange is what stands between two times. The first group holds the words
	// that make a range, as opposed to "and".
	timeRange = regexp.MustCompile(`^(?:( ?[-–] ?| (?:bis|tot|à|a|a las?|às|alle) )| (?:und|oder|en|of|y|o|e|et)(?: las?| le| alle| às)? )`)
)

func isDate(day, month int) bool { return day >= 1 && day <= 31 && month >= 1 && month <= 12 }

func (t *speller) sayDate(day, month int, year string, end int) {
	t.agree()
	if year != "" {
		year = t.yearWords(year)
	}
	t.say(t.g.date(day, t.g.months[month-1], year, t.article), end)
	t.ordered = end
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
	if m == nil || !isDate(atoi(m[3]), atoi(m[2])) || !t.ends(t.i+len(m[0])) && t.at(t.i+len(m[0])) != 'T' {
		return false
	}
	t.sayDate(atoi(m[3]), atoi(m[2]), m[1], t.i+len(m[0]))
	return true
}

// shortDate reads 25/12 after a word such as "on" or right after another date,
// and the German "25.12.".
func (t *speller) shortDate() bool {
	m := shortDatePattern.FindStringSubmatch(t.s[t.i:])
	if m == nil && t.g == german {
		m = dottedDate.FindStringSubmatch(t.s[t.i:])
	}
	listed := t.ordered > 0 && t.i-t.ordered <= len(" und ") // am 14.6., 18.6. und 22.6.
	if m == nil || !listed && !has(t.g.dateWords, t.wordBeforeAny(" '’.,")) || !isDate(atoi(m[1]), atoi(m[2])) || !t.ends(t.i+len(m[0])) {
		return false
	}
	if t.at(t.i+len(m[1])) == '/' && t.isPart(m[0], atoi(m[1]), atoi(m[2])) {
		return false
	}
	t.sayDate(atoi(m[1]), atoi(m[2]), "", t.i+len(m[0]))
	return true
}

// isPart tells the fraction in "bis 1/3 der Menge" from a date. After an article,
// as in "le 3/5 des amis sont venus", only a fraction with a name counts.
func (t *speller) isPart(fraction string, a, b int) bool {
	end := t.i + len(fraction)
	named := t.g.halves[fraction] != ""
	before := t.wordBefore()
	if a >= b || has("am dia día", before) || !named && !has("em até bis op tot van", before) {
		return false
	}
	return t.amountFollows(end) || has(t.g.partWords, t.wordAfter(end)) && !timeAfterDate.MatchString(t.from(end))
}

// dayAndMonth reads the day in "3. Mai" or "1er mai", also when another day
// stands in between. The rest follows by itself.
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
	if day < 1 || day > 31 || !t.monthAt(end) {
		return false
	}
	elided := strings.HasSuffix(t.s[:t.i], "'") || strings.HasSuffix(t.s[:t.i], "’") // l'1 maggio
	if suffix != "" || day == 1 && t.g.firstOfMay && !elided {
		t.sayOrdinal(day, suffix, end)
	} else {
		t.say(t.g.cardinal(day, counting), end)
	}
	return true
}

// monthAt reports whether a month follows at j, perhaps after more days.
func (t *speller) monthAt(j int) bool {
	for range 3 {
		if rest, ok := strings.CutPrefix(t.from(j), t.g.dayMonth); ok && startsWithMonth(t.g.months, rest) {
			return true
		}
		m := nextDay.FindStringSubmatch(t.from(j))
		if m == nil || t.g == german && m[1] == "" {
			return false
		}
		j += len(m[0])
		if t.g == german && monthNumber.MatchString(t.from(j)) { // 24.-26.12.
			return true
		}
	}
	return false
}

func startsWithMonth(months []string, s string) bool {
	const longest = 16 // bytes in a month and the letter behind it
	s = strings.ToLower(s[:min(longest, len(s))])
	for _, m := range months {
		if rest, ok := strings.CutPrefix(s, strings.ToLower(m)); ok {
			next, _ := utf8.DecodeRuneInString(rest)
			return !isWord(next)
		}
	}
	return false
}

// clockTime is something that looks like a time of day, such as 14:30 or 14.30.
type clockTime struct {
	hour, minute int
	second       string
	dotted       bool
	marked       bool // "Uhr" or the like follows, and end is behind it
	end          int
}

func (t *speller) clockAt(i int) (c clockTime, ok bool) {
	m := timePattern.FindStringSubmatch(t.from(i))
	if m == nil {
		return c, false
	}
	c = clockTime{hour: atoi(m[1]), minute: atoi(m[3]), second: m[4], dotted: m[2] == ".", end: i + len(m[0])}
	if t.g.hourMark != nil {
		mark := t.g.hourMark.FindString(t.from(c.end))
		if mark != "" && t.ends(c.end+len(mark)) {
			c.marked = true
			c.end += len(mark)
		}
	}
	next := t.at(c.end)
	goesOn := (next == '.' || next == ',' || next == ':') && isDigit(t.at(c.end+1)) // 1:25.000
	return c, c.hour*60+c.minute <= 24*60 && c.minute < 60 && t.ends(c.end) && !goesOn
}

func (t *speller) time() bool {
	c, ok := t.clockAt(t.i)
	if !ok || !t.isTime(c) {
		return false
	}
	words := t.g.clock(c.hour, c.minute)
	if c.second != "" {
		words += " " + t.g.cardinal(atoi(c.second), counting)
	}
	if between := timeRange.FindString(t.from(c.end)); between != "" {
		t.until = c.end + len(between)
	}
	t.say(words, c.end)
	return true
}

// isTime tells 14.30 from a decimal number. It is a time when "Uhr" follows, or
// when a word such as "um" or a second time says so, but never an amount.
func (t *speller) isTime(c clockTime) bool {
	if c.marked || !c.dotted {
		return true
	}
	if t.amountFollows(c.end) || t.read.dot && t.i-t.read.end <= len(" bis ") { // Version 3.10 bis 3.12
		return false
	}
	if m := timeRange.FindStringSubmatch(t.from(c.end)); m != nil {
		next := c.end + len(m[0])
		other, ok := t.clockAt(next)
		switch {
		case ok && other.marked || t.hourAt(next):
			return true
		case t.counts(c.end): // 4.50 bis 6.50 €
			return false
		case ok && m[1] != "" && other.dotted && c.minute%5 == 0 && other.minute%5 == 0:
			return true
		}
	}
	return t.until > 0 && t.i == t.until || has(t.g.clockWords, t.wordBefore()) ||
		(t.i == 0 || t.at(t.i-1) == '\n') && (c.minute == 0 || entryAfterTime.MatchString(t.from(c.end)))
}

// hourAt reports whether a full hour such as "18 Uhr" stands at j.
func (t *speller) hourAt(j int) bool {
	end := t.digitsEnd(j)
	if end == j || end > j+2 || t.g.hourMark == nil {
		return false
	}
	mark := t.g.hourMark.FindString(t.from(end))
	return mark != "" && t.ends(end+len(mark))
}

// hours reads 14h30. In "1 h 30 min" it reads the hour only, and "14 h" is a
// measure.
func (t *speller) hours() bool {
	if t.g.hours == nil {
		return false
	}
	m := t.g.hours.FindStringSubmatchIndex(t.s[t.i:])
	if m == nil {
		return false
	}
	hour, minute, end := t.scan(t.i), atoi(t.s[t.i+m[4]:t.i+m[5]]), t.i+m[1]
	if strings.HasPrefix(strings.TrimPrefix(t.from(end), " "), "min") {
		u := t.g.units["h"]
		t.say(t.words(hour, u.form)+" "+u.name(hour.single()), t.i+m[4])
		return true
	}
	if atoi(hour.whole) > 24 || minute > 59 || !t.ends(end) {
		return false
	}
	t.say(t.g.clock(atoi(hour.whole), minute), end)
	return true
}
