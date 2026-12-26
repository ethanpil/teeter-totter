package pocket

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// The rules in this file are a port of models/text_chunking.py of Pocket TTS
// (github.com/kyutai-labs/pocket-tts, MIT licence, commit 796abfa). The model was
// trained on text in this form, so it has to be followed exactly.

// textRules are the parts of bundle.json about text.
type textRules struct {
	Replace         map[string]string `json:"replace_characters"`
	NoSemicolons    bool              `json:"remove_semicolons"`
	Capitalize      bool              `json:"capitalize_first_letter"`
	EndWithMark     bool              `json:"append_terminal_punctuation"`
	PadShort        bool              `json:"pad_with_spaces_for_short_inputs"`
	TokensPerPart   int               `json:"max_token_per_chunk"`
	MinSpeechFrames int               `json:"min_frames_before_eos"`
}

const (
	terminal = ".!?…"
	weak     = ",;:-–—"
	closers  = "\"'”’)]»"
	openers  = "\"'“‘([«"
)

var (
	doubledMark = regexp.MustCompile(`([.!?…])\s*[,;:]`)
	endsDecimal = regexp.MustCompile(`\d[.,]\d+[^\p{L}\p{N}_]*$`)
	titles      = " Mr. Mrs. Ms. Dr. Prof. Rev. vs. e.g. i.e. "
)

// prepare brings text into the form the model knows. Text with nothing to say
// becomes "".
func (r *textRules) prepare(text string) string {
	text = strings.TrimSpace(text)
	if len(r.Replace) > 0 {
		var b strings.Builder
		for _, c := range text {
			if by, ok := r.Replace[string(c)]; ok {
				b.WriteString(by)
			} else {
				b.WriteRune(c)
			}
		}
		text = strings.Join(strings.Fields(b.String()), " ")
		text = doubledMark.ReplaceAllString(text, "$1")
	}
	if text == "" {
		return ""
	}
	text = strings.NewReplacer("\n", " ", "\r", " ").Replace(text)
	text = strings.ReplaceAll(text, "  ", " ")
	if r.NoSemicolons {
		text = strings.ReplaceAll(text, ";", ",")
	}
	if r.Capitalize {
		text = capitalize(text)
	}
	if r.EndWithMark {
		text = endWithMark(text)
	}
	if r.PadShort && len(strings.Fields(text)) < 5 {
		text = strings.Repeat(" ", 8) + text
	}
	return text
}

func capitalize(text string) string {
	rest := strings.TrimLeft(text, openers)
	first, n := utf8.DecodeRuneInString(rest)
	if n == 0 {
		return text
	}
	return text[:len(text)-len(rest)] + strings.ToUpper(string(first)) + rest[n:]
}

func endWithMark(text string) string {
	core := strings.TrimRight(text, closers+" ")
	last, _ := utf8.DecodeLastRuneInString(core)
	switch {
	case core == "" || strings.ContainsRune(terminal, last):
		return text
	case strings.ContainsRune(weak, last):
		return strings.TrimRight(core, weak+" ") + "." + strings.TrimSpace(text[len(core):])
	}
	return text + "."
}

// tail is how many frames the makers let the model go on after it has found the
// end: short texts get more.
func tail(text string) int {
	if len(strings.Fields(text)) <= 4 {
		return 5
	}
	return 3
}

// segment is a stretch of text with its length in tokens.
type segment struct {
	tokens int
	text   string
}

// split divides a text into parts of at most limit tokens, at the ends of
// sentences and otherwise at commas. A part that has neither stays too long.
func (r *textRules) split(text string, t *tokenizer, limit int) []string {
	text = strings.TrimSpace(r.prepare(text))
	var found []segment
	for _, s := range t.segments(t.encode(text), t.marks(".", "!", "...", "?")) {
		if s.tokens > limit {
			if parts := t.segments(t.encode(strings.TrimSpace(s.text)), t.marks(",", ";", ":")); len(parts) > 1 {
				found = append(found, parts...)
				continue
			}
		}
		found = append(found, s)
	}
	return pack(glueNumbers(found), limit)
}

// marks returns the tokens that are one of these marks, alone or with a closing
// quotation mark or bracket.
func (t *tokenizer) marks(marks ...string) map[int64]bool {
	out := map[int64]bool{}
	for _, m := range marks {
		for _, c := range append(strings.Split(closers, ""), "") {
			for _, id := range t.encode(m + c) {
				if t.decode([]int64{id}) == m+c {
					out[id] = true
				}
			}
		}
	}
	return out
}

// segments cuts tokens behind marks, unless the mark belongs to a word.
func (t *tokenizer) segments(ids []int64, marks map[int64]bool) []segment {
	var out []segment
	from, afterMark := 0, false
	add := func(to int) {
		out = append(out, segment{to - from, t.decode(ids[from:to])})
		from = to
	}
	for i, id := range ids {
		if marks[id] {
			afterMark = true
			continue
		}
		if afterMark && !t.insideWord(ids, i) {
			if cut := t.skipClosers(ids, i); cut < len(ids) {
				add(cut)
			}
		}
		afterMark = false
	}
	add(len(ids))
	return out
}

// insideWord reports whether the mark before token i is part of a number, an
// address or a title such as "Dr.".
func (t *tokenizer) insideWord(ids []int64, i int) bool {
	after := []rune(t.decode(ids[i-1 : i+1]))
	if len(after) >= 2 && (unicode.IsLetter(after[1]) || unicode.IsNumber(after[1])) {
		return true
	}
	from := max(0, i-6)
	words := strings.Fields(t.decode(ids[from:i]))
	n := len(words)
	return n > 0 && strings.Contains(titles, " "+words[n-1]+" ") && (n > 1 || from == 0)
}

// skipClosers moves a cut behind the quotation marks and brackets that follow.
func (t *tokenizer) skipClosers(ids []int64, i int) int {
	mark, cut := t.decode(ids[i-1:i]), i
	for end := i + 1; end <= min(len(ids), i+8); end++ {
		all := t.decode(ids[i-1 : end])
		after := all[min(len(mark), len(all)):]
		if after == "" || strings.Trim(after, closers+string(utf8.RuneError)) != "" {
			break
		}
		if !strings.ContainsRune(after, utf8.RuneError) {
			cut = end
		}
	}
	return cut
}

// glueNumbers joins what was cut behind a number such as 3.50.
func glueNumbers(list []segment) []segment {
	var out []segment
	for _, s := range list {
		if n := len(out) - 1; n >= 0 && endsDecimal.MatchString(out[n].text) {
			out[n].tokens += s.tokens
			out[n].text = strings.TrimRight(out[n].text, " ") + " " + strings.TrimSpace(s.text)
			continue
		}
		out = append(out, s)
	}
	return out
}

func pack(list []segment, limit int) []string {
	var out []string
	var part segment
	for _, s := range list {
		switch {
		case part.text == "":
			part = s
		case part.tokens+s.tokens > limit:
			out = append(out, strings.TrimSpace(part.text))
			part = s
		default:
			part.text += " " + s.text
			part.tokens += s.tokens
		}
	}
	if part.text != "" {
		out = append(out, strings.TrimSpace(part.text))
	}
	return out
}

// parts is split with one addition of our own: what is still too long is cut
// between words, because the model leaves out or repeats words in long parts.
func (r *textRules) parts(text string, t *tokenizer, limit int) []string {
	var out []string
	for _, p := range r.split(text, t, limit) {
		out = append(out, t.cutWords(p, limit)...)
	}
	return out
}

// cutWords cuts between words into parts of about the same length.
func (t *tokenizer) cutWords(text string, limit int) []string {
	total := len(t.encode(text))
	if total <= limit {
		return []string{text}
	}
	aim := total/(total/limit+1) + 1
	var out []string
	part := ""
	for _, word := range t.words(text, limit) {
		if longer := strings.TrimSpace(part + " " + word); len(t.encode(longer)) <= aim || part == "" {
			part = longer
			continue
		}
		out = append(out, part)
		part = word
	}
	return append(out, part)
}

// words divides text at spaces, and a word that alone is too long, such as an
// address, wherever it has to be.
func (t *tokenizer) words(text string, limit int) []string {
	var out []string
	for _, word := range strings.Fields(text) {
		if len(t.encode(word)) <= limit {
			out = append(out, word)
			continue
		}
		// a character is at most four tokens
		for piece := range slices.Chunk([]rune(word), max(1, limit/4)) {
			out = append(out, string(piece))
		}
	}
	return out
}

// speakable tells characters that make a sound from marks.
func speakable(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// silent are marks that the model leaves out when it does not know them.
const silent = "!?…"

// unsupported reports the characters that a language has no token for. The lists
// come from the tokenizers and are part of the model description. Latin letters are
// never reported: the model gets the bytes of those without a token, such as the H
// in Italian, and says "hotel" well.
func unsupported(spec *core.ModelSpec, c core.Choice, text string) []rune {
	lists, _ := spec.Options["characters"].(map[string]any)
	known, _ := lists[c.Language].(string)
	if known == "" {
		return nil
	}
	var out []rune
	for _, r := range text {
		latin := r < 0x80 && unicode.IsLetter(r)
		if !latin && !unicode.IsSpace(r) && !strings.ContainsRune(known+silent, r) && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}
