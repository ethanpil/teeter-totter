package text

import (
	"regexp"
	"strconv"
	"strings"
)

// Kind says what an Item is.
type Kind int

const (
	KindText Kind = iota
	KindTag
	KindPause
	KindPhonetic // [word](/ipa/)
)

// Item is a stretch of the source. Items are in order and cover all of it.
type Item struct {
	Kind       Kind
	Start, End int     // UTF-16 offsets
	Source     string  // as typed
	Tag        string  // KindTag: the id
	Seconds    float64 // KindPause: as typed, see ClampPause
	Word, IPA  string  // KindPhonetic

	from, to int // byte offsets
}

// Shortest and longest pause, in seconds.
const (
	MinPause     = 0.05
	MaxPause     = 60
	defaultPause = 0.5
)

// ClampPause brings a typed pause into the allowed range.
func ClampPause(seconds float64) float64 { return min(max(seconds, MinPause), MaxPause) }

// Parse finds the markup in src. Bracketed words that are neither markup nor in
// knownTags stay ordinary text.
func Parse(src string, knownTags []string) []Item {
	src = strings.ToValidUTF8(src, "\uFFFD")
	return parse(src, newTagSet(knownTags), newOffsets(src))
}

func parse(src string, tags tagSet, pos *offsets) []Item {
	var items []Item
	add := func(it Item, from, to int) {
		it.from, it.to, it.Source = from, to, src[from:to]
		it.Start, it.End = pos.at(from), pos.at(to)
		items = append(items, it)
	}
	textFrom := 0
	for i := 0; i < len(src); {
		next := strings.IndexAny(src[i:], "[<")
		if next < 0 {
			break
		}
		i += next
		it, n := parseMarkup(src[i:], tags)
		if n == 0 {
			i++
			continue
		}
		if textFrom < i {
			add(Item{Kind: KindText}, textFrom, i)
		}
		add(it, i, i+n)
		i += n
		textFrom = i
	}
	if textFrom < len(src) {
		add(Item{Kind: KindText}, textFrom, len(src))
	}
	return items
}

// parseMarkup reads one markup item at the start of s, which begins with a
// bracket. It returns the length in bytes, or 0 when s is ordinary text.
func parseMarkup(s string, tags tagSet) (Item, int) {
	inner, n := bracketed(s)
	if n == 0 {
		return Item{}, 0
	}
	if s[0] == '[' {
		if ipa, m := phonetics(s[n:]); m > 0 && strings.TrimSpace(inner) != "" {
			return Item{Kind: KindPhonetic, Word: strings.TrimSpace(inner), IPA: ipa}, n + m
		}
	} else if secs, ok := ssmlBreak(inner); ok {
		return Item{Kind: KindPause, Seconds: secs}, n
	}
	if secs, ok := pauseLength(inner); ok {
		return Item{Kind: KindPause, Seconds: secs}, n
	}
	if id, ok := tags.find(inner); ok {
		return Item{Kind: KindTag, Tag: id}, n
	}
	return Item{}, 0
}

// longestBracket bounds the search for a closing bracket, so that a text full
// of opening ones stays fast.
const longestBracket = 200

// bracketed returns what is between the bracket at the start of s and its
// partner on the same line, and the length including both.
func bracketed(s string) (inner string, n int) {
	stop, closing := "[]\n", byte(']')
	if s[0] == '<' {
		stop, closing = "<>\n", '>'
	}
	i := strings.IndexAny(s[1:min(len(s), longestBracket)], stop)
	if i < 0 || s[1+i] != closing {
		return "", 0
	}
	return s[1 : 1+i], i + 2
}

// phonetics reads "(/ipa/)" at the start of s.
func phonetics(s string) (ipa string, n int) {
	if !strings.HasPrefix(s, "(/") {
		return "", 0
	}
	i := strings.IndexAny(s[2:min(len(s), longestBracket)], "/\n")
	if i < 0 || !strings.HasPrefix(s[2+i:], "/)") {
		return "", 0
	}
	ipa = strings.TrimSpace(s[2 : 2+i])
	if ipa == "" {
		return "", 0
	}
	return ipa, 2 + i + 2
}

// pauseLength reads "pause", "pause 1s", "pause 500 ms" or "pause: 1,5 sec".
func pauseLength(inner string) (seconds float64, ok bool) {
	s := strings.ToLower(strings.TrimSpace(inner))
	s, ok = strings.CutPrefix(s, "pause")
	if !ok {
		return 0, false
	}
	if s == "" {
		return defaultPause, true
	}
	if !strings.ContainsAny(s[:1], " :=-") {
		return 0, false
	}
	return parseSeconds(strings.TrimLeft(s, " :=-"))
}

// ssmlBreak reads break time="500ms"/ and break strength="strong"/, which other speech programs use.
func ssmlBreak(inner string) (seconds float64, ok bool) {
	s, ok := strings.CutPrefix(strings.ToLower(inner), "break")
	if !ok || s != "" && strings.IndexByte(" \t/", s[0]) < 0 {
		return 0, false
	}
	if strings.Trim(s, " \t/") == "" {
		return defaultPause, true
	}
	values := map[string]string{}
	for _, m := range reBreakValue.FindAllStringSubmatch(s, -1) {
		values[m[1]] = m[2] + m[3] + m[4]
	}
	if time := values["time"]; time != "" {
		return parseSeconds(time)
	}
	seconds, ok = breakStrengths[values["strength"]]
	return seconds, ok
}

var reBreakValue = regexp.MustCompile(`\s(time|strength)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s/]+))`)

var breakStrengths = map[string]float64{
	"none": MinPause, "x-weak": 0.1, "weak": 0.25, "medium": defaultPause, "strong": 1, "x-strong": 2,
}

func parseSeconds(s string) (float64, bool) {
	unit := strings.IndexFunc(s, func(r rune) bool { return (r < '0' || r > '9') && r != '.' && r != ',' })
	scale := 1.0
	if unit >= 0 {
		switch strings.TrimSpace(s[unit:]) {
		case "s", "sec", "secs", "second", "seconds":
		case "ms", "msec", "milliseconds":
			scale = 0.001
		case "m", "min", "minute", "minutes":
			scale = 60
		default:
			return 0, false
		}
		s = s[:unit]
	}
	v, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 64)
	if err != nil {
		return 0, false
	}
	return v * scale, true
}
