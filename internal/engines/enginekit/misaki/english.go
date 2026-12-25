package misaki

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// english follows misaki/en.py, the front end that Kokoro and Kitten were
// trained with, except that a few rules stand in for its part-of-speech tagger,
// and that espeak-ng says the words that are in no dictionary.
type english struct {
	british bool
	words   *dictionary
	speak   func(string) (string, error) // espeak-ng's sounds for one word
	guessed []string                     // words that came from speak
	err     error                        // the first error of speak
}

func newEnglish(british bool) (*english, error) {
	accent := accentUS
	if british {
		accent = accentGB
	}
	words, err := openDictionary(accent)
	if err != nil {
		return nil, err
	}
	speak := func(word string) (string, error) { return espeakWord(accent, word) }
	return &english{british: british, words: words, speak: speak}, nil
}

// around is what stands next to a word. It settles how "read", "the" or
// "close" are said.
type around struct {
	before, after string // neighbouring words, "," for punctuation, "" for none
	next          sound  // the sound that follows
	afterIsSmall  bool   // the next word starts with a small letter
	past          bool   // the sentence speaks about the past
	shouted       bool   // the words next to it are in capitals
}

// phonemes returns the sounds of a section. It works from the last word to the
// first, because "the" and "a" depend on the sound that follows them.
func (e *english) phonemes(spans []core.Span) (string, []string, error) {
	e.guessed, e.err = nil, nil
	tokens := tokenize(spans, func(ipa string) string { return writtenEnglish(ipa, e.british) })
	quotes := pairQuotes(tokens)
	out := make([]string, len(tokens))
	next := silence
	for i := len(tokens) - 1; i >= 0; i-- {
		t := tokens[i]
		switch {
		case len(t.pieces) == 0:
			out[i] = t.sounds
		case t.isMark():
			out[i] = mark(t.pieces[0], quotes[i])
		default:
			out[i] = e.token(t.pieces, surroundings(tokens, i, next))
		}
		next = firstSound(out[i], next)
		if t.space {
			out[i] += " "
		}
	}
	slices.Reverse(e.guessed)
	return modelEnglish.apply(strings.Join(out, "")), e.guessed, e.err
}

// modelEnglish turns the sounds of misaki's dictionaries into the ones its
// models were trained with.
var modelEnglish = replacements{"ɾ", "T", "ʔ", "t"}

// pairQuotes chooses the direction of straight quotation marks.
func pairQuotes(tokens []token) map[int]string {
	quotes := map[int]string{}
	open := false
	for i, t := range tokens {
		if t.isMark() && t.pieces[0] == `"` {
			quotes[i] = "“"
			if open {
				quotes[i] = "”"
			}
			open = !open
		}
	}
	return quotes
}

// mark returns a punctuation mark as the models know it, or "".
func mark(symbol, quote string) string {
	switch {
	case quote != "":
		return quote
	case strings.Contains(punctuation, symbol):
		return symbol
	case symbol == "-" || symbol == "–":
		return "—"
	}
	return ""
}

func surroundings(tokens []token, i int, next sound) around {
	a := around{next: next}
	if i > 0 {
		a.before = tokens[i-1].key()
	}
	if i+1 < len(tokens) {
		a.after = tokens[i+1].key()
		if tokens[i].space && len(tokens[i+1].pieces) > 0 {
			first, _ := utf8.DecodeRuneInString(tokens[i+1].pieces[0])
			a.afterIsSmall = unicode.IsLower(first)
		}
	}
	a.shouted = shouted(tokens, i)
	start := i
	for start > 0 && !endsSentence(tokens[start]) {
		start--
	}
	for _, t := range tokens[start:min(len(tokens), i+8)] {
		a.past = a.past || pastWords[t.key()]
	}
	return a
}

// shouted reports whether the words on both sides of a token, or on the only
// side that has one, are in capitals.
func shouted(tokens []token, i int) bool {
	words := 0
	for _, at := range []int{i - 1, i + 1} {
		if at < 0 || at >= len(tokens) || len(tokens[at].pieces) == 0 || tokens[at].isMark() {
			continue
		}
		w := strings.Join(tokens[at].pieces, "")
		if w != strings.ToUpper(w) || !strings.ContainsFunc(w, unicode.IsUpper) {
			return false
		}
		words++
	}
	return words > 0
}

func endsSentence(t token) bool {
	return t.isMark() && strings.Contains(".?!", t.pieces[0])
}

// part is a piece of a compound word with its sounds.
type part struct{ text, sounds string }

// token says a run of pieces such as "forty-five" or "TTS2": the longest known
// parts from the right, with weaker stress on some of them.
func (e *english) token(pieces []string, a around) string {
	parts, ok := e.knownParts(pieces, a)
	whole := strings.Join(pieces, "")
	switch {
	case ok:
	case strings.ContainsFunc(whole, unicode.IsDigit):
		return e.separately(pieces)
	default:
		return e.guess(whole)
	}
	separator := ""
	if strings.Contains(whole, "/") || mixesLettersAndDigits(whole) {
		separator = " "
	} else {
		weaken(parts)
	}
	sounds := make([]string, len(parts))
	for i, p := range parts {
		sounds[i] = p.sounds
	}
	return strings.Join(sounds, separator)
}

// knownParts finds dictionary words that cover all pieces. ok is false when
// some piece is in no dictionary.
func (e *english) knownParts(pieces []string, a around) (parts []part, ok bool) {
	for right := len(pieces); right > 0; {
		left, sounds := e.longestKnown(pieces[:right], a)
		if left < 0 {
			return nil, false
		}
		if sounds != "" {
			parts = append(parts, part{strings.Join(pieces[left:right], ""), sounds})
			a.next = firstSound(sounds, silence)
		}
		right = left
	}
	slices.Reverse(parts)
	return parts, true
}

// maxPieces is more than the longest entry of the dictionaries has. The limit
// keeps "a-b-c-d..." from taking seconds.
const maxPieces = 16

// longestKnown says the longest known word at the end of pieces. It returns
// where the word starts, or -1.
func (e *english) longestKnown(pieces []string, a around) (int, string) {
	for left := max(0, len(pieces)-maxPieces); left < len(pieces); left++ {
		s := strings.Join(pieces[left:], "")
		if strings.Trim(s, joiners+".") == "" {
			return left, ""
		}
		if len(pieces)-left > 1 && !startsWord(s) {
			continue
		}
		if sounds, ok := e.word(s, a); ok {
			return left, sounds
		}
	}
	return -1, ""
}

func isLetters(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }) < 0
}

func mixesLettersAndDigits(s string) bool {
	letters := strings.ContainsFunc(s, unicode.IsLetter)
	others := strings.ContainsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !strings.ContainsRune(joiners+",.", r)
	})
	return letters && others
}

// separately says each piece on its own, for "A4-size" and the like.
func (e *english) separately(pieces []string) string {
	var out []string
	for _, p := range pieces {
		if strings.Trim(p, joiners+".") == "" {
			continue
		}
		sounds, ok := "", false
		if first, _ := utf8.DecodeRuneInString(p); unicode.IsLetter(first) {
			sounds, ok = e.word(p, around{})
		}
		if !ok {
			sounds = e.guess(p)
		}
		out = append(out, sounds)
	}
	return strings.Join(out, " ")
}

// weaken lowers the stress of the lighter half of a compound, since "forty-five"
// has one main stress and not two.
func weaken(parts []part) {
	lowerAt := func(i int) { parts[i].sounds = applyStress(parts[i].sounds, lower) }
	if len(parts) == 2 && utf8.RuneCountInString(parts[0].text) == 1 { // "e-mail"
		lowerAt(1)
		return
	}
	stressed := 0
	order := make([]int, len(parts))
	for i, p := range parts {
		order[i] = i
		if strings.Contains(p.sounds, primary) {
			stressed++
		}
	}
	if len(parts) < 2 || stressed <= (len(parts)+1)/2 {
		return
	}
	slices.SortStableFunc(order, func(i, j int) int { return weight(parts[i].sounds) - weight(parts[j].sounds) })
	for _, i := range order[:len(parts)/2] {
		lowerAt(i)
	}
}

// weight orders parts: unstressed ones first, then by length.
func weight(sounds string) int {
	n := 0
	for _, c := range sounds {
		n++
		if strings.ContainsRune("AIOQWYʤʧ", c) { // two sounds each
			n++
		}
	}
	if strings.Contains(sounds, primary) {
		n += math.MaxInt16
	}
	return n
}

// guess says a word that is in no dictionary of the accent.
func (e *english) guess(word string) string {
	if sounds := e.fromCMU(word); sounds != "" {
		return sounds
	}
	raw, err := e.speak(word)
	if err != nil && e.err == nil {
		e.err = err
	}
	e.guessed = append(e.guessed, word)
	return fromEspeakEnglish(raw, e.british)
}

func (e *english) fromCMU(word string) string {
	if e.british {
		return ""
	}
	plain := norm.NFKD.String(strings.ReplaceAll(strings.ToLower(word), "’", "'"))
	plain = strings.Map(func(r rune) rune {
		if unicode.IsMark(r) {
			return -1
		}
		return r
	}, plain)
	if sounds := e.words.column(plain, cmu); sounds != "" {
		return sounds
	}
	if stem, ok := strings.CutSuffix(plain, "'s"); ok {
		if sounds := e.words.column(stem, cmu); sounds != "" {
			return e.addS(sounds)
		}
	}
	return ""
}
