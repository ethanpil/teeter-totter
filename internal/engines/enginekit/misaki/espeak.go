package misaki

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/espeak"
)

// espeakWord returns espeak-ng's sounds for text without punctuation.
func espeakWord(voice, text string) (string, error) {
	// U+0361 is the tie espeak-ng places best; "^" is easier to work with.
	clauses, err := espeak.Phonemize(voice, text, espeak.Options{Tie: '\u0361'})
	if err != nil {
		return "", err
	}
	var words []string
	for _, c := range clauses {
		words = append(words, strings.Fields(c.IPA)...)
	}
	ipa := espeak.StripLanguageFlags(strings.Join(words, " "))
	return strings.TrimSpace(strings.ReplaceAll(ipa, "\u0361", string(tie))), nil
}

// foreign follows misaki/espeak.py: every language but English.
type foreign struct {
	voice string // of espeak-ng
}

func (f *foreign) phonemes(spans []core.Span) (string, []string, error) {
	var b strings.Builder
	for _, s := range spans {
		if s.IPA != "" {
			b.WriteString(writtenIPA(s.IPA))
			continue
		}
		sounds, err := f.text(s.Text)
		if err != nil {
			return "", nil, err
		}
		b.WriteString(sounds)
	}
	return b.String(), nil, nil
}

// sameMark brings punctuation to the marks that the models know.
var sameMark = strings.NewReplacer("«", "“", "»", "”", "„", "“", "।", ".", "॥", ".")

// text says the parts between punctuation marks, and keeps the marks.
func (f *foreign) text(s string) (string, error) {
	var b strings.Builder
	for _, p := range splitMarks(sameMark.Replace(norm.NFC.String(s))) {
		if p.marks {
			b.WriteString(p.text)
			continue
		}
		sounds, err := espeakWord(f.voice, p.text)
		if err != nil {
			return "", err
		}
		b.WriteString(f.convert(sounds, p.text))
	}
	return b.String(), nil
}

// convert turns espeak-ng's sounds for text into misaki's.
func (f *foreign) convert(sounds, text string) string {
	sounds = diphthongs.apply(sounds)
	sounds = strings.NewReplacer(string(tie), "", "-", "").Replace(sounds)
	if f.voice != "ru" {
		// espeak-ng 1.52.0.1 writes a glide in "mia" that the models never heard.
		sounds = strings.ReplaceAll(sounds, "ʲ", "")
	}
	if f.voice == "hi" {
		sounds = hindiFlap(sounds, text)
	}
	return sounds
}

var flap = regexp.MustCompile(`r\.([^\s.,?!;:…])`)

// hindiFlap repairs the sound of ड़ and ढ़, which espeak-ng writes as "r.".
func hindiFlap(sounds, text string) string {
	sounds = strings.ReplaceAll(sounds, "r.h", "ɽʰ")
	sounds = flap.ReplaceAllString(sounds, "ɽ$1")
	if strings.ContainsAny(text, "\u095C\u095D") || strings.Contains(text, "\u0921\u093C") || strings.Contains(text, "\u0922\u093C") {
		sounds = strings.ReplaceAll(sounds, "r.", "ɽ")
	}
	return sounds
}

type markedPart struct {
	text  string
	marks bool // punctuation and the space around it
}

// splitMarks separates words from punctuation. A comma or point between two
// digits belongs to the number.
func splitMarks(s string) []markedPart {
	var out []markedPart
	c := []rune(s)
	add := func(from, to int, marks bool) {
		if to > from {
			out = append(out, markedPart{string(c[from:to]), marks})
		}
	}
	from := 0
	for i := 0; i < len(c); {
		end := marksEnd(c, i)
		if end == i {
			i++
			continue
		}
		add(from, i, false)
		add(i, end, true)
		from, i = end, end
	}
	add(from, len(c), false)
	return out
}

// marksEnd returns where a run of marks and spaces that starts at c[i] ends, or
// i when there is no mark.
func marksEnd(c []rune, i int) int {
	end := i
	for {
		next := end
		for at(c, next, unicode.IsSpace) {
			next++
		}
		if next == len(c) || !isMarkAt(c, next) {
			// Space at either end of the text stays, next to a written sound.
			if end > i || i == 0 || next == len(c) {
				return next
			}
			return i
		}
		end = next + 1
	}
}

func isMarkAt(c []rune, i int) bool {
	switch c[i] {
	case ',', '.':
		return !(i > 0 && unicode.IsDigit(c[i-1]) && at(c, i+1, unicode.IsDigit))
	}
	return strings.ContainsRune(";:!?¡¿—…\"«»“”(){}[]", c[i])
}
