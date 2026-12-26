package text

import (
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// cleanHidden drops hidden characters, joins letters with their accents and turns
// letters in fancy styles into plain ones.
// It is safe for every language.
func cleanHidden(s string) string {
	if isPlainASCII(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	before := rune(0)
	for i, r := range s {
		switch {
		case r == replacementChar:
			r = ' '
		case r == '\u00A0' || r == '\u202F' || r == '\u2009':
			if betweenDigitGroups(s, i, utf8.RuneLen(r)) { // 10 000 is one number
				continue
			}
			r = ' '
		case r == '\u2010' || r == '\u2011': // hyphens from Word and chatbots
			r = '-'
		case isHidden(r) && !isJoinerInWord(r, before):
			continue
		case r != '\n' && unicode.IsSpace(r):
			r = ' '
		}
		b.WriteRune(plainLetter(r))
		before = r
	}
	return norm.NFC.String(b.String())
}

// smallCapitals are used on the web as a style; no model knows them.
var smallCapitals = func() map[rune]rune {
	plain := map[rune]rune{}
	letters := []rune("abcdefghijklmnoprstuvwyz")
	for i, r := range []rune("ᴀʙᴄᴅᴇꜰɢʜɪᴊᴋʟᴍɴᴏᴘʀꜱᴛᴜᴠᴡʏᴢ") {
		plain[r] = letters[i]
	}
	return plain
}()

// plainLetter returns the ordinary form of letters and digits in a fancy style:
// 𝓗, 𝐇, Ⓗ, Ｈ and ʜ. People paste them from social media.
func plainLetter(r rune) rune {
	switch {
	case r < 0x250:
		return r
	case r >= 0x1D400 && r <= 0x1D7FF, // mathematical letters and digits
		r >= 0x2102 && r <= 0x2134,                  // the older ones, such as ℋ
		r >= 0x24B6 && r <= 0x24E9,                  // in circles
		r >= 0xFF10 && r <= 0xFF5A && isWordRune(r): // full width
		if plain := []rune(norm.NFKC.String(string(r))); len(plain) == 1 {
			return plain[0]
		}
	}
	if plain, ok := smallCapitals[r]; ok {
		return plain
	}
	return r
}

func isPlainASCII(s string) bool {
	for i := range len(s) {
		if c := s[i]; c >= 0x7F || c < ' ' && c != '\n' && c != '\t' && c != '\r' {
			return false
		}
	}
	return true
}

func betweenDigitGroups(s string, i, n int) bool {
	after := s[i+n:]
	return i > 0 && isDigit(s[i-1]) && len(after) >= 3 && isDigit(after[0]) && isDigit(after[1]) && isDigit(after[2]) &&
		(len(after) == 3 || !isDigit(after[3]))
}

const markupBytes = "*_`~[]<&|\\#>-+="

// cleanMarkup drops emoji and the symbols of Markdown and HTML, keeping the
// words. lineStart is true when s begins a line, where list and heading marks
// can stand. In English, web addresses, e-mail addresses and the star of a "4*
// hotel" are left for tidyEnglish, which says them.
func cleanMarkup(s string, lineStart, english bool) string {
	if isPlainASCII(s) && !strings.ContainsAny(s, markupBytes) {
		return s
	}
	c := cleaner{s: s, english: english}
	c.b.Grow(len(s))
	if lineStart {
		c.i = lineMarks(s)
	}
	for c.i < len(s) {
		c.step()
	}
	return c.b.String()
}

// lineMarks measures heading, quote and list marks at the start of a line.
func lineMarks(s string) int {
	i := 0
	for {
		rest := strings.TrimLeft(s[i:], " \t\n")
		at := len(s) - len(rest)
		n := 0
		switch {
		case strings.HasPrefix(rest, "#"):
			n = len(rest) - len(strings.TrimLeft(rest, "#"))
			if n > 6 {
				return at
			}
		case strings.HasPrefix(rest, "[ ] "), strings.HasPrefix(rest, "[x] "), strings.HasPrefix(rest, "[X] "):
			n = 3
		case rest != "" && strings.ContainsRune(">-*+•◦▪‣–", firstRune(rest)):
			n = utf8.RuneLen(firstRune(rest))
		}
		if n == 0 || n < len(rest) && rest[n] != ' ' && rest[n] != '\t' && rest[0] != '>' {
			return at
		}
		i = at + n
	}
}

type cleaner struct {
	s string
	i int
	b strings.Builder

	english   bool // tidyEnglish comes next
	stars     int  // single stars dropped so far
	highlight int  // where the second mark of ==these words== stands
}

func (c *cleaner) step() {
	r, n := utf8.DecodeRuneInString(c.s[c.i:])
	rest := c.s[c.i+n:]
	before, after := c.around(n)
	if c.english && isWordRune(r) && !isWordRune(before) && c.address() {
		return
	}
	switch {
	case isEmoji(r) || isEmojiPart(r) && !isJoinerInWord(r, before):
		c.put(" ", n)
	case strings.ContainsRune("*_-=~#", r):
		c.repeated(byte(r))
	case r == '`':
		if isWordRune(before) && isWordRune(after) { // don`t
			c.put("'", n)
		} else {
			c.put("", n)
		}
	case r == '[':
		c.put(gap(before, after), n)
	case r == ']':
		c.put(gap(before, after), n+linkTarget(rest))
	case r == '!' && strings.HasPrefix(rest, "[") && !isWordRune(before): // ![picture](file)
		c.put("", n)
	case r == '\\':
		c.put(" ", n)
	case r == '|':
		c.cell(before, n)
	case r == '<':
		if m := htmlTag(c.s[c.i:]); m > 0 {
			c.put(" ", m)
		} else {
			c.put("<", n)
		}
	case r == '&':
		c.entity()
	default:
		c.put(c.s[c.i:c.i+n], n)
	}
}

// address copies a web or e-mail address, unless an HTML entity such as "&nbsp;"
// hides in it.
func (c *cleaner) address() bool {
	raw, kind := addressAt(c.s[c.i:])
	if kind != webAddress && kind != mailAddress || strings.Contains(raw, ";") {
		return false
	}
	c.put(raw, len(raw))
	return true
}

func (c *cleaner) put(out string, n int) {
	c.b.WriteString(out)
	c.i += n
}

// around returns the characters on both sides of the n bytes at c.i.
func (c *cleaner) around(n int) (before, after rune) {
	return lastRune(c.s[:c.i]), firstRune(c.s[c.i+n:])
}

// gap keeps two words apart when a mark between them goes away.
func gap(before, after rune) string {
	if isWordRune(before) && isWordRune(after) {
		return " "
	}
	return ""
}

// repeated handles runs of one symbol: emphasis, rules, dashes and snake_case.
func (c *cleaner) repeated(mark byte) {
	n := 1
	for c.i+n < len(c.s) && c.s[c.i+n] == mark {
		n++
	}
	before, after := c.around(n)
	run := c.s[c.i : c.i+n]
	inWord := isWordRune(before) && isWordRune(after)
	switch {
	case mark == '-' && n >= 2:
		switch {
		case strings.TrimSpace(c.s[:c.i]) == "", strings.TrimSpace(c.s[c.i+n:]) == "":
			c.put(" ", n)
		case isWordRune(after) && before == ' ': // --option
			c.put("", n)
		default:
			c.put("—", n)
		}
	case mark == '*' && n == 1 && between(c.s, c.i, isDigit): // 5 * 3
		c.put("*", n)
	case mark == '*' && n == 1 && c.english && c.stars%2 == 0 && c.isStarRating():
		c.put("*", n)
	case mark == '_' && inWord:
		c.put(" ", n)
	case mark == '=' && n == 2 && (c.i > 0 && c.i == c.highlight || c.opensHighlight(before)):
		c.put("", n)
	case mark == '*', mark == '_', mark == '~' && n >= 2, n >= 3:
		if run == "*" {
			c.stars++
		}
		c.put(gap(before, after), n)
	default:
		c.put(run, n)
	}
}

var reStarRating = regexp.MustCompile(`^[1-7]\* (?:(?:and|or|to) [1-7]\*|(?:hotels?|hostels?|inns?|resorts?|restaurants?|accommodation|service|reviews?|ratings?)\b)`)

// isStarRating spots the "4*" of a "4* hotel".
func (c *cleaner) isStarRating() bool {
	return c.i > 0 && (c.i == 1 || strings.IndexByte(" (-", c.s[c.i-2]) >= 0) && reStarRating.MatchString(c.s[c.i-1:])
}

// opensHighlight looks for the partner of the "==" at the reading position. In
// "a == b" there is none.
func (c *cleaner) opensHighlight(before rune) bool {
	from := c.i + 2
	rest := c.s[from:min(len(c.s), from+longestBracket)]
	n := strings.Index(rest, "==")
	if n <= 0 || isWordRune(before) || rest[0] == ' ' || rest[n-1] == ' ' || isWordRune(firstRune(rest[n+2:])) {
		return false
	}
	c.highlight = from + n
	return true
}

// between reports whether the nearest non-space bytes around s[i] both pass ok.
func between(s string, i int, ok func(byte) bool) bool {
	l, r := strings.TrimRight(s[:i], " "), strings.TrimLeft(s[i+1:], " ")
	return l != "" && r != "" && ok(l[len(l)-1]) && ok(r[0])
}

// longestTag bounds the search for the end of a link or an HTML tag.
const longestTag = 2000

// linkTarget measures the "(address)" that follows the text of a Markdown link.
func linkTarget(s string) int {
	if !strings.HasPrefix(s, "(") {
		return 0
	}
	s = s[:min(len(s), longestTag)]
	end := strings.IndexAny(s, ")\n")
	if end < 0 || s[end] != ')' || !strings.ContainsAny(s[:end], "/.#") {
		return 0
	}
	return end + 1
}

// cell turns a table's column line into a short pause.
func (c *cleaner) cell(before rune, n int) {
	filled := strings.TrimRight(c.s[:c.i], " |") != ""
	more := strings.Trim(c.s[c.i+n:], " |-:\n") != ""
	if filled && more && before != '|' {
		c.put(", ", n)
		return
	}
	c.put(" ", n)
}

func (c *cleaner) entity() {
	rest := c.s[c.i:]
	if end := strings.IndexByte(rest[:min(len(rest), 12)], ';'); end > 1 {
		if plain := html.UnescapeString(rest[:end+1]); plain != rest[:end+1] {
			c.put(strings.ReplaceAll(plain, "\u00A0", " "), end+1)
			return
		}
	}
	c.put("&", 1)
}

var htmlNames = func() map[string]bool {
	names := map[string]bool{}
	for _, n := range strings.Fields(`a abbr article aside b blockquote body br button caption center cite code dd del
		details div dl dt em figcaption figure font footer form h1 h2 h3 h4 h5 h6 head header hr html i iframe img
		input ins kbd label li link main mark meta nav ol option p pre q s samp script section select small span
		strike strong style sub summary sup svg table tbody td textarea tfoot th thead time title tr tt u ul var
		video speak voice prosody emphasis say-as sub phoneme`) {
		names[n] = true
	}
	return names
}()

// htmlTag measures an HTML or SSML tag, or a comment, at the start of s. Only
// real tag names count, so "a <word> here" stays text.
func htmlTag(s string) int {
	s = s[:min(len(s), longestTag)]
	if strings.HasPrefix(s, "<!--") {
		if end := strings.Index(s, "-->"); end > 0 {
			return end + 3
		}
	}
	end := strings.IndexByte(s, '>')
	if end < 0 {
		return 0
	}
	if !htmlNames[tagName(s[:end])] {
		return 0
	}
	return end + 1
}

// tagName returns the name of the HTML tag that s begins with, in lower case.
func tagName(s string) string {
	name := strings.TrimPrefix(s[1:], "/")
	if stop := strings.IndexAny(name, " />\t\n"); stop >= 0 {
		name = name[:stop]
	}
	return strings.ToLower(name)
}
