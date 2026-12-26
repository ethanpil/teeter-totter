package phonon

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/phonon/spoken"
)

// The rules in this file follow github.com/gradium-ai/xn-ptts (commit 1102157,
// MIT or Apache License 2.0), which divides text for this model.

const (
	partTokens     = 50  // sentences are put together up to this many tokens
	sentenceTokens = 200 // a longer sentence is cut
)

// textRules say what happens to a text before the model gets it.
type textRules struct {
	normalize  bool // write numbers and symbols as words
	prepare    bool // begin with a capital and end with a full stop
	partTokens int
}

// text is one part of a text, ready for the model.
type text struct {
	words string
	ids   []int64
}

// read divides a text into parts that the model can manage. Parts with nothing
// to say are left out.
func (t *tokenizer) read(all string, r textRules) []text {
	if r.normalize {
		all = spoken.English(all)
	}
	return slices.DeleteFunc(t.parts(all, r), func(p text) bool { return !strings.ContainsFunc(p.words, speakable) })
}

func (t *tokenizer) parts(all string, r textRules) []text {
	var out []text
	for _, part := range t.group(t.part(all, r).ids, r) {
		out = append(out, t.fit(t.part(part, r), r)...)
	}
	return out
}

func (t *tokenizer) part(words string, r textRules) text {
	words = strings.Join(strings.Fields(words), " ")
	if r.prepare {
		words = prepare(words)
	}
	return text{words, t.encode(words)}
}

// speakable tells characters that make a sound from marks.
func speakable(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// prepare brings the start and the end into the form that the model knows.
func prepare(words string) string {
	if words == "" {
		return ""
	}
	first, n := utf8.DecodeRuneInString(words)
	words = strings.ToUpper(string(first)) + words[n:]
	if last, _ := utf8.DecodeLastRuneInString(words); speakable(last) {
		words += "."
	}
	return words
}

// group cuts tokens behind sentences and puts short sentences together.
func (t *tokenizer) group(ids []int64, r textRules) []string {
	var out []string
	part, size := "", 0
	for _, s := range t.sentences(ids, r.normalize) {
		words := t.decode(s)
		switch {
		case size == 0:
			part = words
		case size+len(s) > r.partTokens:
			out = append(out, part)
			part, size = words, 0
		default:
			part += " " + words
		}
		size += len(s)
	}
	if size > 0 {
		out = append(out, part)
	}
	return out
}

// sentences cuts behind every full stop, as the makers' program does, or only
// where a space follows. The first turns "U.S." into "U. S.". That does no harm
// once numbers and addresses are words, but would spoil a "4.59".
func (t *tokenizer) sentences(ids []int64, anywhere bool) [][]int64 {
	var out [][]int64
	from, ended := 0, false
	for i, id := range ids {
		ends := slices.Contains([]string{".", "!", "?", "..."}, strings.TrimSpace(t.decode([]int64{id})))
		if ended && !ends && (anywhere || strings.HasPrefix(t.pieces[id].text, space)) {
			out = append(out, ids[from:i])
			from = i
		}
		ended = ends
	}
	if from < len(ids) {
		out = append(out, ids[from:])
	}
	return out
}

// fit halves a part that is too long, until every piece is short enough.
func (t *tokenizer) fit(p text, r textRules) []text {
	if len(p.ids) <= sentenceTokens {
		return []text{p}
	}
	words := strings.Fields(p.words)
	separator := " "
	at := 0
	if len(words) > 1 {
		at = t.middle(words)
	} else { // one endless word, such as an address
		words, separator = strings.Split(p.words, ""), ""
		at = len(words) / 2
	}
	left, right := strings.Join(words[:at], separator), strings.Join(words[at:], separator)
	return append(t.fit(t.part(left, r), r), t.fit(t.part(right, r), r)...)
}

const closers = "\"')]"

// middle returns how many words to put before the cut: up to the end of a
// sentence, a comma, or else any word, whichever is nearest to the middle.
func (t *tokenizer) middle(words []string) int {
	const least = sentenceTokens / 4 // on both sides
	ends, total := make([]int, len(words)), 0
	for i, w := range words {
		total += len(t.encode(w))
		ends[i] = total
	}
	nearest := func(fits func(i int) bool) int {
		best, distance := 0, total+1
		for i := range len(words) - 1 {
			if d := max(2*ends[i]-total, total-2*ends[i]); d < distance && fits(i) {
				best, distance = i+1, d
			}
		}
		return best
	}
	for _, marks := range []string{".!?", ",;:"} {
		at := nearest(func(i int) bool {
			last, _ := utf8.DecodeLastRuneInString(strings.TrimRight(words[i], closers))
			return strings.ContainsRune(marks, last) && ends[i] >= least && total-ends[i] >= least
		})
		if at > 0 {
			return at
		}
	}
	return nearest(func(int) bool { return true })
}

// unsupported reports the characters that the model cannot read, after its text
// rules have replaced those they know. The list of characters comes from the
// tokenizer and is part of the model description.
func unsupported(spec *core.ModelSpec, _ core.Choice, text string) []rune {
	known, _ := spec.Options["characters"].(string)
	if known == "" {
		return nil
	}
	var out []rune
	for _, r := range text {
		if unicode.IsSpace(r) || slices.Contains(out, r) || strings.ContainsRune(known, r) {
			continue
		}
		// in front of a number, where most signs have a meaning
		if said := spoken.English("a " + string(r) + "1"); strings.ContainsRune(said, r) {
			out = append(out, r)
		}
	}
	return out
}
