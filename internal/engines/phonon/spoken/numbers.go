package spoken

import (
	"slices"
	"strconv"
	"strings"
)

var digitNames = [10]string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}

// spell names every digit and letter of a code.
func spell(code string) string {
	var out []string
	for _, c := range code {
		if isDigit(c) {
			out = append(out, digitNames[c-'0'])
		} else if c != '-' {
			out = append(out, string(c))
		}
	}
	return strings.Join(out, " ")
}

// large writes 1234567 as "1 million 234 thousand 567".
func large(v int64) string {
	var out []string
	for _, scale := range []struct {
		size int64
		name string
	}{{1e9, " billion"}, {1e6, " million"}, {1e3, " thousand"}, {1, ""}} {
		if n := v / scale.size % 1000; n != 0 {
			out = append(out, strconv.FormatInt(n, 10)+scale.name)
		}
	}
	return strings.Join(out, " ")
}

// quantity reads "1,234.5!" as "1 thousand 234 point 5" and "!".
func quantity(word string) (said, end string, ok bool) {
	if len(word) >= 2 && word[0] == '0' && isDigit(rune(word[1])) {
		return "", "", false
	}
	rest, negative := strings.CutPrefix(word, "-")
	whole, _ := leading(rest, func(c rune) bool { return isDigit(c) || c == ',' })
	whole = strings.TrimRight(whole, ",")
	rest = rest[len(whole):]
	decimals := ""
	if after, ok := strings.CutPrefix(rest, "."); ok {
		if digits, more := leading(after, isDigit); digits != "" {
			decimals, rest = digits, more
		}
	}
	v, err := strconv.ParseInt(strings.ReplaceAll(whole, ",", ""), 10, 64)
	if err != nil || v >= 1e12 || !all(rest, isMark) {
		return "", "", false
	}
	said = strconv.FormatInt(v, 10)
	if v >= 1000 && (v < 1900 || v >= 2100) { // those between are read as years
		said = large(v)
	}
	if decimals != "" {
		said += " point " + decimals
	}
	if negative {
		said = "minus " + said
	}
	return said, rest, true
}

// leading divides s behind the characters of a kind that it starts with.
func leading(s string, is func(rune) bool) (head, rest string) {
	n := strings.IndexFunc(s, func(c rune) bool { return !is(c) })
	if n < 0 {
		n = len(s)
	}
	return s[:n], s[n:]
}

func number(word string) (string, bool) {
	body, end := cutMarks(word)
	if isNumber(body) && (len(body) >= 2 && body[0] == '0' || len(body) >= 7 && !strings.HasSuffix(body, "000")) {
		return spell(body) + end, true
	}
	for _, rule := range []wordRule{numberRange, decimalRange, ratio, version} {
		if said, ok := rule(body); ok {
			return said + end, true
		}
	}
	if said, end, ok := quantity(word); ok {
		return said + end, true
	}
	return numberAndWord(word)
}

// numberAndWord reads the number of "100-year-old".
func numberAndWord(word string) (string, bool) {
	n, rest, found := strings.Cut(word, "-")
	if !found || !isLetter(first(rest)) {
		return "", false
	}
	said, end, ok := quantity(n)
	return said + "-" + rest, ok && end == ""
}

// numberRange reads "10-20", "1999-2004" and "2019-21".
func numberRange(body string) (string, bool) {
	from, to, _ := strings.Cut(body, "-")
	if !isNumber(from) || !isNumber(to) {
		return "", false
	}
	small := func(s string) bool { return len(s) <= 3 && (s == "0" || s[0] != '0') }
	isYear := len(from) == 4 && (from[0] == '1' || strings.HasPrefix(from, "20"))
	rises := false
	switch {
	case small(from) && small(to):
		a, _ := strconv.Atoi(from)
		b, _ := strconv.Atoi(to)
		rises = a < b
	case isYear && len(to) == 4:
		rises = from < to && (to[0] == '1' || strings.HasPrefix(to, "20"))
	case isYear && len(to) == 2:
		rises = from[2:] < to
	}
	return from + " to " + to, rises
}

// decimalRange reads "0.5-1.5" and "1-1.5".
func decimalRange(body string) (string, bool) {
	from, to, _ := strings.Cut(body, "-")
	small := func(s string) bool {
		whole, decimals, hasPoint := strings.Cut(s, ".")
		if !hasPoint {
			decimals = "0"
		}
		return isNumber(whole) && len(whole) <= 3 && (whole == "0" || whole[0] != '0') && isNumber(decimals) && len(decimals) <= 3
	}
	if !strings.Contains(body, ".") || !small(from) || !small(to) {
		return "", false
	}
	a, _, _ := quantity(from)
	b, _, _ := quantity(to)
	return a + " to " + b, true
}

// ratio reads "3:1" and "1:1,000".
func ratio(body string) (string, bool) {
	from, to, _ := strings.Cut(body, ":")
	if !isNumber(from) || len(from) > 3 {
		return "", false
	}
	said, end, ok := quantity(to)
	switch {
	case strings.Contains(to, ","):
		return from + " to " + said, ok && end == ""
	case len(to) != 1:
		return "", false
	case !ok:
		said = to
	}
	return from + " to " + said, true
}

// version reads "v2.4".
func version(body string) (string, bool) {
	if first(body) != 'v' && first(body) != 'V' {
		return "", false
	}
	major, minor, _ := strings.Cut(body[1:], ".")
	if !isNumber(major) || !isNumber(minor) {
		return "", false
	}
	if len(minor) > 1 && minor[0] == '0' {
		minor = strings.ReplaceAll(strings.Join(strings.Split(minor, ""), " "), "0", "oh")
	}
	return "V " + major + " point " + minor, true
}

func areaUnit(before string, words []string) (string, int) {
	if !isDigit(last(before)) {
		return "", 0
	}
	body, end := cutMarks(words[0])
	if head, rest := leading(words[0], isPlain); first(rest) >= 0x80 {
		body, end = head, rest
	}
	if said := areas[body]; said != "" {
		return said + end, 1
	}
	return "", 0
}

// units have the form for "1" and the one for other numbers.
var units = map[string][2]string{
	"hp": {"horsepower", "horsepower"}, "mAh": {"milliamp hours", "milliamp hours"}, "kWh": {"kilowatt hours", "kilowatt hours"},
	"m": {"meter", "meters"}, "ml": {"milliliter", "milliliters"}, "mL": {"milliliter", "milliliters"}, "L": {"liter", "liters"},
}

// unit reads "5 m", and the hours of "open 9-5".
func unit(before string, words []string) (string, int) {
	body, end := cutMarks(words[0])
	if said, ok := openingHours(before, body); ok {
		return said + end, 1
	}
	if !isDigit(last(before)) && !strings.HasSuffix(before, " thousand") && !strings.HasSuffix(before, " million") && !strings.HasSuffix(before, " billion") {
		return "", 0
	}
	names, ok := units[body]
	if !ok {
		return "", 0
	}
	if before == "1" {
		return names[0] + end, 1
	}
	return names[1] + end, 1
}

func openingHours(before, body string) (string, bool) {
	before, _ = cutMarks(before)
	if !slices.Contains([]string{"open", "opens", "hours"}, strings.ToLower(before)) {
		return "", false
	}
	from, to, _ := strings.Cut(body, "-")
	return from + " to " + to, isHour(from) && isHour(to)
}

// isHour reports 1 to 12.
func isHour(s string) bool {
	n, ok := twoDigits(s)
	return ok && n >= 1 && n <= 12
}

// twoDigits reads a number with one or two digits.
func twoDigits(s string) (int, bool) {
	if len(s) > 2 || !isNumber(s) {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// digitGroups spells telephone numbers and other codes in several groups:
// "+1 800 555 0199" and "SW1A 1AA 2".
func digitGroups(_ string, words []string) (string, int) {
	international := strings.HasPrefix(words[0], "+")
	var groups []string
	end := ""
	for i, w := range words {
		body, m := cutMarks(w)
		if i == 0 {
			body = strings.TrimPrefix(body, "+")
		}
		if len(body) < 1 || len(body) > 8 || !all(body, isDigitOrCapital) || !some(body, isDigit) {
			break
		}
		groups = append(groups, body)
		if m != "" {
			end = m
			break
		}
	}
	if !isCode(groups, international) {
		return "", 0
	}
	for i := range groups {
		groups[i] = spell(groups[i])
	}
	said := strings.Join(groups, ", ") + end
	if international {
		said = "plus " + said
	}
	return said, len(groups)
}

func isDigitOrCapital(c rune) bool { return isDigit(c) || isUpper(c) }

// isCode tells a code from a few numbers in a row, such as years.
func isCode(groups []string, international bool) bool {
	isYear := func(g string) bool { return len(g) == 4 && (g[:2] == "19" || g[:2] == "20") }
	switch {
	case len(groups) >= 3:
		return slices.ContainsFunc(groups, func(g string) bool { return !isYear(g) })
	case len(groups) == 2:
		return international || groups[0][0] == '0' || groups[1][0] == '0'
	}
	return false
}

// cardEnding reads "ending in -4402".
func cardEnding(before string, words []string) (string, int) {
	if !slices.Contains([]string{"ending", "ends", "ended"}, strings.ToLower(before)) || words[0] != "in" || len(words) < 2 {
		return "", 0
	}
	body, end := cutMarks(words[1])
	code, ok := strings.CutPrefix(body, "-")
	if !ok || !some(code, isDigit) || !all(code, func(c rune) bool { return isDigitOrCapital(c) || c == '-' }) {
		return "", 0
	}
	return "in " + spell(code) + end, 2
}
