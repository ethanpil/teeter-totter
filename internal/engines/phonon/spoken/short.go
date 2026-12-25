package spoken

import (
	"slices"
	"strconv"
	"strings"
)

var weekdays = map[string]string{
	"Mon": "Monday", "Tue": "Tuesday", "Wed": "Wednesday", "Thu": "Thursday", "Fri": "Friday", "Sat": "Saturday", "Sun": "Sunday",
}

var shortWords = map[string]string{
	"Lt": "Lieutenant", "Lt.": "Lieutenant", "Col.": "Colonel", "Sgt.": "Sergeant", "Sgt": "Sergeant",
	"Capt.": "Captain", "Cpl.": "Corporal", "Gen.": "General", "Adm.": "Admiral", "Sen.": "Senator", "Sens.": "Senators",
	"Rep.": "Representative", "Reps.": "Representatives", "Gov.": "Governor", "Pres.": "President", "Det.": "Detective",
	"Insp.": "Inspector", "Supt.": "Superintendent", "Ft.": "Fort", "Mt.": "Mount",
	"Jan.": "January", "Feb.": "February", "Mar.": "March", "Apr.": "April", "Jun.": "June", "Jul.": "July", "Aug.": "August",
	"Sep.": "September", "Sept.": "September", "Oct.": "October", "Nov.": "November", "Dec.": "December",
	"Mon.": "Monday", "Tue.": "Tuesday", "Tues.": "Tuesday", "Wed.": "Wednesday", "Thu.": "Thursday", "Thur.": "Thursday",
	"Thurs.": "Thursday", "Fri.": "Friday", "Sat.": "Saturday", "Sun.": "Sunday",
	"vol.": "volume", "Vol.": "Volume", "ed.": "edition", "approx.": "approximately", "Approx.": "Approximately",
	"dept.": "department", "Dept.": "Department", "vs.": "versus", "Est.": "Estimated",
	"w/": "with", "W/": "With", "w/o": "without", "W/o": "Without",
}

func shortWord(word string) (string, bool) {
	body, end := cutMarks(word)
	if from, to, ok := strings.Cut(body, "-"); ok { // Mon-Fri
		a, b := weekdays[strings.TrimSuffix(from, ".")], weekdays[strings.TrimSuffix(to, ".")]
		return a + " to " + b + strings.TrimPrefix(end, "."), a != "" && b != ""
	}
	if rest, ok := strings.CutPrefix(end, "."); ok {
		body, end = body+".", rest
	}
	said, ok := shortWords[body]
	return said + end, ok
}

var numbered = strings.Fields("Chapter Part Volume Vol. Book Act Article Phase Episode Season War Section Appendix Stage Round Level Tier")

// shortInContext reads what depends on its neighbours: "Act III", "Elm St.",
// "12 fl. oz." and "Est. 1999".
func shortInContext(before string, words []string) (string, int) {
	word, end := cutMarks(words[0])
	next, nextEnd := "", ""
	if len(words) > 1 {
		next, nextEnd = cutMarks(words[1])
	}
	if b, _ := cutMarks(before); slices.Contains(numbered, b) {
		if n, ok := roman(word); ok {
			return strconv.Itoa(n) + end, 1
		}
	}
	switch {
	case word == "St" && strings.HasPrefix(end, ".") && isUpper(first(before)) && !isUpper(first(next)):
		if len(words) > 1 {
			end = end[1:]
		}
		return "Street" + end, 1
	case word == "fl" && end == "." && next == "oz":
		return "fluid ounces" + strings.TrimPrefix(nextEnd, "."), 2
	case word == "fl" && isFloor(before):
		return "floor" + strings.TrimPrefix(end, "."), 1
	case word == "Est" && end == "." && len(next) == 4 && isNumber(next):
		return "Established", 1
	}
	return "", 0
}

// roman reads a Roman number from I to LXXXIX. "L" alone is taken as a letter.
func roman(s string) (int, bool) {
	tens := []string{"", "X", "XX", "XXX", "XL", "L", "LX", "LXX", "LXXX"}
	ones := []string{"", "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX"}
	if s == "" || s == "L" {
		return 0, false
	}
	for t := range tens {
		for o := range ones {
			if tens[t]+ones[o] == s {
				return 10*t + o, true
			}
		}
	}
	return 0, false
}

// isFloor reports "3rd", "ground" and other words before "fl.".
func isFloor(word string) bool {
	word = strings.ToLower(word)
	for _, end := range []string{"st", "nd", "rd", "th"} {
		if n, ok := strings.CutSuffix(word, end); ok && isNumber(n) {
			return true
		}
	}
	return slices.Contains([]string{"ground", "top", "first", "second", "third", "fourth"}, word)
}

func lieutenantColonel(_ string, words []string) (string, int) {
	if len(words) < 2 || words[0] != "Lt" {
		return "", 0
	}
	if rank, end := cutMarks(words[1]); rank == "Col" {
		return "Lieutenant Colonel" + end, 2
	}
	return "", 0
}

// stretched shortens a letter that stands three times or more, as in "yesss".
func stretched(word string) (string, bool) {
	body, end := cutMarks(word)
	if !all(body, isLatin) || all(body, isUpper) {
		return "", false
	}
	var out strings.Builder
	found := false
	for rest := body; rest != ""; {
		letter := rest[:1]
		n := len(rest) - len(strings.TrimLeft(rest, letter))
		if n >= 3 && strings.Contains("aeiouyhwAEIOUYHW", letter) {
			out.WriteString(letter)
			found = true
		} else {
			out.WriteString(rest[:n])
		}
		rest = rest[n:]
	}
	return out.String() + end, found
}
