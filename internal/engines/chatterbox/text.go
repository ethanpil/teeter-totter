package chatterbox

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// text is one section, ready for the language model.
type text struct {
	words   string
	ids     []int64
	letters int // that take time to say: letters, digits and spaces
	digits  int
	tags    int
}

func (t *tokenizer) read(words string, tidy bool) text {
	if tidy {
		words = prepare(words)
	}
	out := text{words: words}
	for _, p := range t.split(words) {
		if id, ok := t.tags[p]; ok {
			out.ids = append(out.ids, id)
			out.tags++
			continue
		}
		for _, w := range pretokenize(p) {
			out.ids = t.pieces.Append(out.ids, w)
		}
		for _, r := range p {
			if unicode.IsLetter(r) || unicode.IsNumber(r) || r == ' ' {
				out.letters++
			}
			if unicode.IsNumber(r) {
				out.digits++
			}
		}
	}
	return out
}

var marks = strings.NewReplacer("…", ", ", ":", ",", "—", "-", "–", "-", "“", `"`, "”", `"`, "‘", "'", "’", "'")

// prepare writes text the way the model learned it. It follows punc_norm in
// tts_turbo.py of github.com/resemble-ai/chatterbox (MIT licence).
func prepare(s string) string {
	s = strings.Join(strings.FieldsFunc(s, isSpace), " ")
	if s == "" {
		return ""
	}
	if r, n := utf8.DecodeRuneInString(s); unicode.IsLower(r) {
		s = strings.ToUpper(string(r)) + s[n:]
	}
	s = strings.ReplaceAll(marks.Replace(s), " ,", ",")
	s = strings.TrimRight(s, " ")
	if !strings.ContainsRune(".!?-,", rune(s[len(s)-1])) {
		s += "."
	}
	return s
}

// isSpace also knows the four separators that count as spaces in Python.
func isSpace(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f }

func readable(r rune) bool { return unicode.Is(unicode.Latin, r) || unicode.IsDigit(r) }

// foreign returns the letters, each once, of other scripts than ours.
func foreign(s string) string {
	var out strings.Builder
	seen := map[rune]bool{}
	for _, r := range s {
		if unicode.IsLetter(r) && !readable(r) && !seen[r] {
			seen[r] = true
			out.WriteRune(r)
		}
	}
	return out.String()
}
