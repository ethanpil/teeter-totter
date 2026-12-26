package text

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// symbolWords are symbols that are simply said by name.
var symbolWords = map[rune]string{
	'&': "and", '%': "percent", '×': "times", '÷': "divided by", '±': "plus or minus", '≈': "about",
	'≠': "is not equal to", '≤': "is at most", '≥': "is at least", '√': "square root of", '∞': "infinity", '∑': "sum of",
	'→': "to", '©': "copyright", '§': "section", '♯': "sharp", '♭': "flat", '‰': "per thousand", '°': "degrees",
	'^': "to the power of", '=': "equals",
	'α': "alpha", 'β': "beta", 'γ': "gamma", 'δ': "delta", 'Δ': "delta", 'ε': "epsilon", 'θ': "theta",
	'λ': "lambda", 'µ': "mu", 'π': "pi", 'ρ': "rho", 'σ': "sigma", 'Σ': "sigma", 'τ': "tau", 'φ': "phi",
	'ω': "omega", 'Ω': "omega",
}

// silentSymbols have no spoken form.
const silentSymbols = "®™•·¶←↑↓{}\\~_<>"

func (t *tidier) symbol() {
	r, n := utf8.DecodeRuneInString(t.s[t.i:])
	end := t.i + n
	before, after := t.before(), firstRune(t.s[end:])
	switch {
	case isCurrency(r):
		if !t.money(currencies[r], end) {
			t.say(currencies[r].many, end)
		}
	case r == '(':
		if !t.phone() {
			t.copy(end)
		}
	case (r == '+' || r == '-' || r == '−' || r == '–') && t.zoneOffset(r, end):
	case r == '+':
		if !t.phone() {
			t.say("plus", end)
		}
	case r == '-' || r == '−' || r == '–':
		t.dash(r, before, after, end)
	case r == '.' && isDigit(t.at(end)) && !isWordRune(before) && before != '.':
		t.number()
	case after == '=' && typedSigns[reComparison.FindString(t.s[t.i:])] != 0:
		sign := reComparison.FindString(t.s[t.i:])
		t.say(symbolWords[typedSigns[sign]], t.i+len(sign))
	case r == '.' || r == '!' || r == '?':
		t.marks()
	case r == '\'' && isDecade(t.s[end:]): // '90s
		t.i = end
	case r == '#' && before >= 'A' && before <= 'G' && len(wordBefore(t.s, t.i)) == 1: // C#
		t.say("sharp", end)
	case r == '#' || r == '@':
		t.sign(r, end)
	case r == '/':
		t.slash(before, after, end)
	case r == '~' && isDigit(t.at(end)):
		t.say("about", end)
	case r == '<' && before == ' ' && t.heart():
	case r == '<' && (t.amountAhead(end) || before == ' ' && t.compared(end)):
		t.say("is less than", end)
	case r == '>' && before != '-' && before != '=' && (t.amountAhead(end) || t.betweenVariables(end)):
		t.say("is greater than", end)
	case r == '*' && nextIs(t.s[end:], isDigit):
		t.say("times", end)
	case r == '*' && unicode.IsDigit(before) && after == ' ': // a 4* hotel
		t.say("star", end)
	case r == '§' && after == '§':
		t.say("sections", end+n)
	case isSuperscript(r):
		t.superscript(before)
	case (r == '&' || r == '=') && t.at(end) == byte(r): // a && b
		t.i = end
	case (unicode.Is(unicode.Greek, r)) && (isWordRune(before) || isWordRune(after)):
		t.copy(end) // a Greek word, not a symbol
	case symbolWords[r] != "":
		t.say(symbolWords[r], end)
	case strings.ContainsRune(silentSymbols, r):
		t.copyAs(" ", end)
	case r == '*' || r == '#':
		t.i = end
	default:
		t.copy(end)
	}
}

// typedSigns are what "<=" and the like stand for.
var typedSigns = map[string]rune{"<=": '≤', ">=": '≥', "!=": '≠', "!==": '≠'}

var (
	reComparison  = regexp.MustCompile(`^[<>!]=+`)
	reAmountAhead = regexp.MustCompile(`^ ?[-−]?[$£€¥]?\.?\d`)
	reWordAhead   = regexp.MustCompile(`^ ([\p{Ll}(]\pL*)[^\n>@]*(?:\n|$)`)
	reOperand     = regexp.MustCompile(`^ ?[^\s×□✕]`) // not the buttons of a window: "− □ ×"
	reSum         = regexp.MustCompile(`^ ?[\d.,+*/×÷()%$£€¥ −-]+=`)
	reVariables   = regexp.MustCompile(`(?:^|[^\pL\d'])\pL $`)
	reVariable    = regexp.MustCompile(`^ \pL(?:[^\pL\d']|$)`)
	reHeart       = regexp.MustCompile(`^<3(?: *$| *!| +<3)`)
	reLovers      = regexp.MustCompile(`(?i)\b(?:I|we|you|they) $`)
	reYearBefore  = regexp.MustCompile(`\b(?:19|20)\d\d ?$`)
	reMonthAhead  = regexp.MustCompile(`^ ?` + monthPattern + `\.? \d`)
	reZoneBefore  = regexp.MustCompile(`\b(?:UTC|GMT) ?$`)
	reOffset      = regexp.MustCompile(`^(\d{1,2})(?::(\d\d))?\b`)
)

// amountAhead spots "< 5" and "p<.05", but not "<name>.05".
func (t *tidier) amountAhead(end int) bool {
	return reAmountAhead.MatchString(t.s[end:]) && (t.at(end) != '.' || len(wordBefore(t.s, t.i)) == 1)
}

// compared spots "price < limit", but not "the < option", "< and >" or "Click < Back".
func (t *tidier) compared(end int) bool {
	m := reWordAhead.FindStringSubmatch(firstBytes(t.s[end:], 200))
	return t.betweenVariables(end) || m != nil && m[1] != "and" && m[1] != "or" && m[1] != "of" && !strings.EqualFold(wordBefore(t.s, t.i), "the")
}

// betweenVariables spots "a > b". Between words, ">" shows the way through menus.
func (t *tidier) betweenVariables(end int) bool {
	return reVariables.MatchString(t.recent()) && reVariable.MatchString(t.s[end:])
}

// heart reads "I <3 you".
func (t *tidier) heart() bool {
	end := t.i + len("<3")
	switch {
	case !strings.HasPrefix(t.s[t.i:], "<3"):
		return false
	case reLovers.MatchString(t.recent()) && t.at(end) == ' ':
		t.say("love", end)
	case reHeart.MatchString(t.s[t.i:]), strings.HasSuffix(t.recent(), "<3 "):
		t.i = end
	default:
		return false
	}
	return true
}

// zoneOffset reads the "-5" in "UTC-5" and "UTC-05:00".
func (t *tidier) zoneOffset(sign rune, end int) bool {
	m := reOffset.FindStringSubmatch(t.s[end:])
	if m == nil || !reZoneBefore.MatchString(t.recent()) {
		return false
	}
	words := "minus "
	if sign == '+' {
		words = "plus "
	}
	words += t.grouped(m[1])
	if m[2] != "" && m[2] != "00" {
		words += " " + t.grouped(m[2])
	}
	t.say(words, end+len(m[0]))
	return true
}

// isSum tells "10 - 5 = 5" from "pages 10 - 20".
func (t *tidier) isSum(end int) bool { return strings.Contains(firstBytes(t.s[end:], 30), "=") }

// copyAs writes something other than the source, without counting it as words.
func (t *tidier) copyAs(s string, end int) {
	t.b.WriteString(s)
	t.last, t.spoken = lastRune(s), false
	t.i = end
}

func nextIs(s string, ok func(byte) bool) bool { return ok(firstByte(strings.TrimLeft(s, " "))) }

func isDecade(s string) bool {
	return len(s) >= 3 && isDigit(s[0]) && s[1] == '0' && s[2] == 's' && !isWordRune(firstRune(s[3:]))
}

var reExponent = regexp.MustCompile(`\d[eE]$`)

func (t *tidier) dash(r, before, after rune, end int) {
	number := unicode.IsDigit(after) || after == '.' && isDigit(t.at(end+1)) || isCurrency(after)
	spaced := before == ' ' && after == ' '
	switch {
	case number && !isWordRune(before) && before != ')' && before != '%',
		r == '−' && reOperand.MatchString(t.s[end:]) && (len(wordBefore(t.s, t.i)) < 2 || spaced && nextIs(t.s[end:], isDigit)),
		spaced && reAmountAhead.MatchString(t.s[end:]) && t.isSum(end),
		unicode.IsDigit(after) && reExponent.MatchString(t.recent()): // 1e-5
		t.say("minus", end)
	case after == '>': // ->
		t.say("to", end+1)
	case reMonthAhead.MatchString(t.s[end:]) && reYearBefore.MatchString(t.recent()): // Nov. 2023–Jan. 2024
		t.say("to", end)
	case unicode.IsLetter(before) && unicode.IsDigit(after): // COVID-19
		t.copyAs(" ", end)
	case spaced && between(t.s, t.i, isDigit): // pages 10 - 20
		t.say("to", end)
	case spaced:
		t.copyAs("—", end)
	default:
		t.copyAs("-", end)
	}
}

// marks shortens runs such as "!!!" and "....", which can make a model stumble.
func (t *tidier) marks() {
	end := t.i
	for c := t.at(end); c == '.' || c == '!' || c == '?'; c = t.at(end) {
		end++
	}
	run := t.s[t.i:end]
	switch {
	case strings.Trim(run, ".") == "":
		if len(run) > 3 {
			run = "..."
		} else if len(run) == 2 {
			run = "."
		}
		t.copyAs(run, end)
		if t.missingSpace(end, run) {
			t.copyAs(" ", end)
		}
	case strings.Contains(run, "?"):
		t.copyAs("?", end)
	default:
		t.copyAs("!", end)
	}
}

// missingSpace spots two sentences without a space between them: "end.Start".
func (t *tidier) missingSpace(end int, run string) bool {
	i := end - 2
	return run == "." && isUpper(t.at(end)) && i > 0 && t.s[i] >= 'a' && t.s[i] <= 'z' && t.s[i-1] >= 'a' && t.s[i-1] <= 'z'
}

func (t *tidier) sign(r rune, end int) {
	c := t.at(end)
	switch {
	case r == '#' && isDigit(c):
		t.say("number", end)
	case r == '#' && unicode.IsLetter(firstRune(t.s[end:])):
		t.hashtag(end)
	case r == '@':
		t.say("at", end)
	default:
		t.i = end
	}
}

// hashtag splits #SaveTheDate into words.
func (t *tidier) hashtag(from int) {
	tag := t.s[from:]
	if n := strings.IndexFunc(tag, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) && r != '_' }); n >= 0 {
		tag = tag[:n]
	}
	t.say("hashtag "+splitCamel(tag), from+len(tag))
}

func splitCamel(tag string) string {
	s := []rune(tag)
	var b strings.Builder
	for i, c := range s {
		newWord := i > 0 && unicode.IsUpper(c) && (!unicode.IsUpper(s[i-1]) || i+1 < len(s) && !unicode.IsUpper(s[i+1]) && s[i+1] != '_')
		if c == '_' {
			b.WriteByte(' ')
			continue
		}
		if newWord && s[i-1] != '_' {
			b.WriteByte(' ')
		}
		b.WriteRune(c)
	}
	return b.String()
}

const timeUnits = `(?:second|sec|minute|min|hour|hr|day|week|wk|month|mo|year|yr)`

var (
	reCountedBefore = regexp.MustCompile(`(?:\d(?: ?[a-z]+)?|\b(?:times|once|twice)) ?$`)
	reTimeAhead     = regexp.MustCompile(`^ ?` + timeUnits + `(?:$|[^-\pL\d ]| +(?:$|[^\d ]))`) // not "5/month 6"
	reTimeBefore    = regexp.MustCompile(`\b` + timeUnits + ` ?$`)
)

func (t *tidier) slash(before, after rune, end int) {
	spaced := before == ' ' && after == ' '
	switch {
	case spaced == (after == ' ') && reTimeAhead.MatchString(t.s[end:]) && reCountedBefore.MatchString(t.recent()) && !reTimeBefore.MatchString(t.recent()): // 5 times/day
		t.i = end
		t.perWord()
	case spaced && between(t.s, t.i, isDigit) && reSum.MatchString(firstBytes(t.s[end:], 30)):
		t.say("divided by", end)
	case spaced:
		t.copyAs(",", end)
	default:
		t.copyAs(" ", end)
	}
}

const superscripts = "⁰¹²³⁴⁵⁶⁷⁸⁹"

func isSuperscript(r rune) bool { return r == '⁻' || strings.ContainsRune(superscripts, r) }

func (t *tidier) superscript(before rune) {
	end, digits, minus := t.i, "", ""
	for {
		r, n := utf8.DecodeRuneInString(t.s[end:])
		if !isSuperscript(r) {
			break
		}
		if r == '⁻' {
			minus = "minus "
		} else {
			for i, s := range []rune(superscripts) {
				if s == r {
					digits += string(rune('0' + i))
				}
			}
		}
		end += n
	}
	switch {
	case digits == "":
		t.i = end
	case digits == "2" && minus == "":
		t.say("squared", end)
	case digits == "3" && minus == "":
		t.say("cubed", end)
	case unicode.IsDigit(before) || len(wordBefore(t.s, t.i)) == 1:
		t.say("to the power of "+minus+t.cardinal(digits), end)
	default: // a footnote mark
		t.say(minus+t.cardinal(digits), end)
	}
}

// ---- web and e-mail addresses, file names ----------------------------------

var domainEndings = wordSet(`com org net edu gov mil io dev app ai co info biz tv fm uk de fr es nl eu ca au nz jp cn ie
	ch se dk pl pt br mx ru za kr`)

var fileEndings = wordSet(`txt md pdf doc docx xls xlsx ppt pptx csv json xml yml yaml html htm css js ts py go rs java
	cpp exe zip rar gz jpg jpeg png gif svg webp mp3 mp4 wav flac ogg mov avi mkv log ini cfg sh bat dll`)

// longestAddress keeps a text without spaces, such as a picture pasted as
// letters, from being searched to its end at every word.
const longestAddress = 1000

// addressEnd measures what stands before the next space or bracket, and says
// whether it has a mark that every address has.
func addressEnd(s string) (end int, possible bool) {
	for ; end < len(s); end++ {
		if end == longestAddress {
			return end, false
		}
		switch s[end] {
		case ' ', '\n', '\t', '"', '<', '>', '(', ')', '|', '`':
			return end, possible
		case '@', '.', '/':
			possible = true
		}
	}
	return end, possible
}

// addressAt returns the address that s begins with, without the punctuation and
// the emphasis marks behind it.
func addressAt(s string) (raw string, kind addressKind) {
	end, possible := addressEnd(s)
	if !possible {
		return "", notAddress
	}
	raw = strings.TrimRight(s[:end], `.,;:!?'*_~]}…`)
	return raw, addressKindOf(raw)
}

// address says a web address, e-mail address or file name at the reading
// position.
func (t *tidier) address() bool {
	raw, kind := addressAt(t.s[t.i:])
	if kind == notAddress {
		return false
	}
	t.say(tidyDigits(speakAddress(raw, kind), t.numberSpeaker), t.i+len(raw))
	return true
}

type addressKind int

const (
	notAddress addressKind = iota
	webAddress
	mailAddress
	fileName
)

func addressKindOf(raw string) addressKind {
	lower := strings.ToLower(raw)
	if i := strings.Index(lower, "://"); i > 1 && strings.Trim(lower[:i], "abcdefghijklmnopqrstuvwxyz") == "" {
		return webAddress
	}
	if strings.HasPrefix(lower, "www.") && len(lower) > 4 {
		return webAddress
	}
	name, host, mail := strings.Cut(strings.TrimPrefix(lower, "mailto:"), "@")
	if mail {
		if name != "" && !strings.ContainsAny(name, "/@") && isHost(host) && strings.Contains(host, ".") {
			return mailAddress
		}
		return notAddress
	}
	host, _, _ = strings.Cut(lower, "/")
	if !isHost(host) {
		return notAddress
	}
	dot := strings.LastIndexByte(host, '.')
	switch {
	case dot < 1, dot == 1 && (isDigit(host[0]) || raw[2:] != lower[2:]), strings.Trim(host, "0123456789.") == "":
		return notAddress
	case domainEndings[host[dot+1:]]:
		return webAddress
	case fileEndings[host[dot+1:]] && len(host) == len(lower):
		return fileName
	}
	return notAddress
}

func isHost(s string) bool {
	return s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789.-_") == "" && !strings.Contains(s, "..") && s[0] != '.'
}

var addressWords = map[rune]string{
	'.': " dot ", '/': " slash ", '-': " dash ", '_': " underscore ", '@': " at ", '+': " plus ", ':': " colon ",
	'~': " tilde ", '&': " and ", '=': " equals ", '%': " percent ",
}

// speakAddress spells out the marks in an address. The part after "?" or "#" is
// for computers and is not said.
func speakAddress(raw string, kind addressKind) string {
	if kind == webAddress {
		if _, rest, ok := strings.Cut(raw, "://"); ok {
			raw = rest
		}
		if len(raw) > 4 && strings.EqualFold(raw[:4], "www.") {
			raw = raw[4:]
		}
		if i := strings.IndexAny(raw, "?#"); i > 0 {
			raw = raw[:i]
		}
		raw = strings.TrimRight(raw, "/.")
		if plain, err := url.PathUnescape(raw); err == nil && utf8.ValidString(plain) {
			raw = plain
		}
	} else if len(raw) > 7 && strings.EqualFold(raw[:7], "mailto:") {
		raw = raw[7:]
	}
	var b strings.Builder
	for _, r := range raw {
		switch word, ok := addressWords[r]; {
		case ok:
			b.WriteString(word)
		case isWordRune(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// tidyDigits turns the digits inside an address into words.
func tidyDigits(s string, n numberSpeaker) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if !isDigit(s[i]) {
			b.WriteByte(s[i])
			i++
			continue
		}
		end := digitsEnd(s, i)
		if i > 0 && s[i-1] != ' ' {
			b.WriteByte(' ')
		}
		switch {
		case isYear(s[i:end]):
			b.WriteString(n.year(s[i:end]))
		case end-i > 3:
			b.WriteString(spellDigits(s[i:end]))
		default:
			b.WriteString(n.cardinal(s[i:end]))
		}
		if end < len(s) && s[end] != ' ' {
			b.WriteByte(' ')
		}
		i = end
	}
	return b.String()
}

func digitsEnd(s string, i int) int {
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return i
}

func isYear(digits string) bool { return len(digits) == 4 && digits >= "1100" && digits <= "2099" }
