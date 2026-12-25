package spoken

import (
	"slices"
	"strconv"
	"strings"
)

type day struct {
	day, month int
	year       string // may be empty
}

var (
	months     = strings.Fields("January February March April May June July August September October November December")
	monthDays  = []int{31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	zones      = strings.Fields("CET CEST UTC GMT BST EST EDT PST PDT CST CDT MST MDT IST JST AEST AEDT")
	beforeTime = strings.Fields("at by until till before after since from between")
)

func newDay(d, m, year string) (day, bool) {
	number, ok1 := twoDigits(d)
	month, ok2 := twoDigits(m)
	if !ok1 || !ok2 || month < 1 || month > 12 || number < 1 || number > monthDays[month-1] {
		return day{}, false
	}
	return day{number, month, year}, true
}

func (d day) String() string {
	end := "th"
	switch d.day {
	case 1, 21, 31:
		end = "st"
	case 2, 22:
		end = "nd"
	case 3, 23:
		end = "rd"
	}
	said := "the " + strconv.Itoa(d.day) + end + " of " + months[d.month-1]
	if d.year != "" {
		said += " " + d.year
	}
	return said
}

// isPlainDay reports whether day and month cannot be mixed up: 25/12, 5/5.
func (d day) isPlainDay() bool { return d.day > 12 || d.day == d.month }

// date reads "2024-03-15", "15.03.2024" and "25/12", and "5:00pm". A date such
// as 03/04/2024, which has two meanings, stays as it is.
func date(word string) (string, bool) {
	body, end := cutMarks(word)
	if hour, half, ok := strings.Cut(body, ":00"); ok && isHalfOfDay(half) && isHour(hour) {
		return withoutZero(hour) + " " + half + end, true
	}
	d, ok := dayAndMonth(body)
	if ok && d.isPlainDay() {
		return d.String() + end, true
	}
	switch {
	case strings.Contains(body, "-"):
		d, ok = yearFirst(body)
	case strings.Contains(body, "/"):
		d, ok = yearLast(body, "/")
		ok = ok && d.isPlainDay()
	default:
		d, ok = yearLast(body, ".")
	}
	if !ok {
		return "", false
	}
	return d.String() + end, true
}

func withoutZero(hour string) string { return strings.TrimPrefix(hour, "0") }

func isHalfOfDay(s string) bool {
	return slices.Contains([]string{"am", "pm", "a.m", "p.m", "a.m.", "p.m."}, strings.ToLower(s))
}

func yearFirst(body string) (day, bool) {
	p := strings.Split(body, "-")
	if len(p) != 3 || len(p[0]) != 4 || !isNumber(p[0]) || len(p[1]) != 2 || len(p[2]) != 2 ||
		!strings.HasPrefix(p[0], "19") && !strings.HasPrefix(p[0], "20") {
		return day{}, false
	}
	return newDay(p[2], p[1], p[0])
}

func yearLast(body, separator string) (day, bool) {
	p := strings.Split(body, separator)
	if len(p) != 3 || len(p[2]) != 4 || !isNumber(p[2]) || p[2][0] != '1' && p[2][0] != '2' {
		return day{}, false
	}
	return newDay(p[0], p[1], p[2])
}

// dayAndMonth reads "25/12".
func dayAndMonth(word string) (day, bool) {
	body, _ := cutMarks(word)
	d, m, _ := strings.Cut(body, "/")
	if len(m) != 2 {
		return day{}, false
	}
	return newDay(d, m, "")
}

// dayRange reads "1/02 to 15/02", where only the second day says which number is
// the month.
func dayRange(_ string, words []string) (string, int) {
	if len(words) < 3 {
		return "", 0
	}
	from, ok1 := dayAndMonth(words[0])
	to, ok2 := dayAndMonth(words[2])
	between, _ := cutMarks(words[1])
	_, mark := cutMarks(words[0])
	if !ok1 || !ok2 || to.day <= 12 || mark != "" || between != "to" && between != "until" {
		return "", 0
	}
	_, end := cutMarks(words[2])
	return from.String() + " " + words[1] + " " + to.String() + end, 3
}

// hourBeforeNoon reads the hour of "5:00 pm".
func hourBeforeNoon(_ string, words []string) (string, int) {
	if len(words) < 2 {
		return "", 0
	}
	hour, ok := strings.CutSuffix(words[0], ":00")
	if half, _ := cutMarks(words[1]); !ok || !isHour(hour) || !isHalfOfDay(half) {
		return "", 0
	}
	return withoutZero(hour), 1
}

// clock reads times such as "15:00", "10:00 EST" and "9:05:07". "12:30" stays as
// it is, because the model can read it.
func clock(before string, words []string) (string, int) {
	body, end := cutMarks(words[0])
	next, nextEnd := "", ""
	if len(words) > 1 {
		next, nextEnd = cutMarks(words[1])
	}
	p := strings.Split(body, ":")
	hour, ok := twoDigits(p[0])
	if !ok || len(p) < 2 || len(p) > 3 || !isSixty(p[1]) || !isSixty(p[len(p)-1]) || isHalfOfDay(next) {
		return "", 0
	}
	zone := end == "" && slices.Contains(zones, next)
	before, _ = cutMarks(before)
	isTime := zone || slices.Contains(beforeTime, strings.ToLower(before)) || end == "" && startsRange(words)
	said := strconv.Itoa(hour)
	switch full := len(p) == 2 && p[1] == "00"; {
	case len(p) == 3:
		said += " " + sayZero(p[1]) + " " + sayZero(p[2])
	case full && hour == 0:
		said = "midnight"
	case full && hour >= 13 && hour <= 23:
		said += " hundred"
	case full && hour <= 12 && isTime:
		said += " o'clock"
	case full && p[0][0] == '0':
		said = "oh " + said + " hundred"
	case zone && hour <= 23:
		said = body
	default:
		return "", 0
	}
	if zone {
		return said + " " + strings.Join(strings.Split(next, ""), " ") + nextEnd, 2
	}
	return said + end, 1
}

func isSixty(s string) bool {
	n, ok := twoDigits(s)
	return ok && len(s) == 2 && n < 60
}

func sayZero(s string) string {
	if s[0] == '0' {
		return "oh " + s[1:]
	}
	return s
}

// startsRange reports "9:00 to 17:00".
func startsRange(words []string) bool {
	if len(words) < 3 {
		return false
	}
	between, _ := cutMarks(words[1])
	to, _ := cutMarks(words[2])
	hour, minute, _ := strings.Cut(to, ":")
	_, ok := twoDigits(hour)
	return ok && isSixty(minute) && slices.Contains([]string{"to", "and", "until"}, strings.ToLower(between))
}
