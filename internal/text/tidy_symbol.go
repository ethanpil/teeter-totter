package text

import (
	"net/url"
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
	case r == '+':
		if !t.phone() {
			t.say("plus", end)
		}
	case r == '-' || r == '−' || r == '–':
		t.dash(r, before, after, end)
	case r == '.' && isDigit(t.at(end)) && !isWordRune(before) && before != '.':
		t.number()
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
	case r == '<' && nextIs(t.s[end:], isDigit):
		t.say("is less than", end)
	case r == '>' && nextIs(t.s[end:], isDigit) && before != '-' && before != '=':
		t.say("is greater than", end)
	case r == '*' && nextIs(t.s[end:], isDigit):
		t.say("times", end)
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

func (t *tidier) dash(r, before, after rune, end int) {
	number := unicode.IsDigit(after) || after == '.' && isDigit(t.at(end+1)) || isCurrency(after)
	switch {
	case number && !isWordRune(before) && before != ')' && before != '%':
		t.say("minus", end)
	case after == '>': // ->
		t.say("to", end+1)
	case unicode.IsLetter(before) && unicode.IsDigit(after): // COVID-19
		t.copyAs(" ", end)
	case before == ' ' && after == ' ' && between(t.s, t.i, isDigit): // 10 - 5
		if strings.Contains(firstBytes(t.s[end:], 30), "=") {
			t.say("minus", end)
		} else {
			t.say("to", end)
		}
	case before == ' ' && after == ' ':
		t.copyAs("—", end)
	case r == '−':
		t.say("minus", end)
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
	case r == '#' && isASCIILetter(c):
		t.hashtag(end)
	case r == '@':
		t.say("at", end)
	default:
		t.i = end
	}
}

// hashtag splits #SaveTheDate into words.
func (t *tidier) hashtag(from int) {
	end := from
	for isASCIILetter(t.at(end)) || t.at(end) == '_' {
		end++
	}
	t.say("hashtag "+splitCamel(t.s[from:end]), end)
}

func splitCamel(s string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		newWord := i > 0 && isUpper(c) && (!isUpper(s[i-1]) || i+1 < len(s) && !isUpper(s[i+1]) && s[i+1] != '_')
		if c == '_' {
			b.WriteByte(' ')
			continue
		}
		if newWord && s[i-1] != '_' {
			b.WriteByte(' ')
		}
		b.WriteByte(c)
	}
	return b.String()
}

func (t *tidier) slash(before, after rune, end int) {
	if before == ' ' && after == ' ' {
		t.copyAs(",", end)
		return
	}
	t.copyAs(" ", end)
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

// addressEnd measures what stands before the next space or bracket, and says
// whether it has a mark that every address has.
func addressEnd(s string) (end int, possible bool) {
	for ; end < len(s); end++ {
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
	case dot < 2 || strings.Trim(host, "0123456789.") == "":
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
