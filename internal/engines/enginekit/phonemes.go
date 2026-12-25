// Package enginekit holds what several engines need: phonemes from espeak-ng,
// typed IPA, the letters a voice cannot read, voices that are files of numbers,
// voices made from recordings, noise from a seed, and splitting text into the
// pieces of a tokenizer. Test helpers are in enginetest.
package enginekit

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/espeak"
)

// Sentence is a part of a section as phonemes.
type Sentence struct {
	Phonemes string
	// Ended tells that a mark or an empty line closed the sentence. It is false
	// when the text just stopped, so that more can be joined to it.
	Ended bool
}

// Join turns spans into sentences. Text goes through phonemize, and typed IPA is
// put between the results as it is, in the same sentence. Tags are skipped.
//
// A mark right after typed IPA, as in "[Wayne](/wˈeɪn/).", is handled here,
// because espeak-ng has no sound for text that is only a mark and drops it.
func Join(spans []core.Span, phonemize func(text string) ([]Sentence, error)) ([]Sentence, error) {
	var j joiner
	for _, s := range spans {
		switch {
		case s.IPA != "":
			j.add(s.IPA)
			j.afterIPA = true
		case s.Text != "":
			if err := j.text(s.Text, phonemize); err != nil {
				return nil, err
			}
		}
	}
	return j.out, nil
}

type joiner struct {
	out      []Sentence
	space    bool // the source has a space before what comes next
	afterIPA bool
}

func (j *joiner) text(text string, phonemize func(string) ([]Sentence, error)) error {
	if j.afterIPA {
		mark, rest := leadingMark(text)
		if mark != 0 {
			last := &j.out[len(j.out)-1]
			last.Phonemes += string(mark)
			last.Ended = endsSentence(mark)
			text = rest
		}
		j.afterIPA = false
	}
	first, _ := utf8.DecodeRuneInString(text)
	j.space = j.space || unicode.IsSpace(first)
	sentences, err := phonemize(text)
	if err != nil {
		return err
	}
	for _, s := range sentences {
		j.add(s.Phonemes)
		j.out[len(j.out)-1].Ended = s.Ended
	}
	last, _ := utf8.DecodeLastRuneInString(text)
	j.space = j.space || unicode.IsSpace(last)
	return nil
}

// add continues the open sentence or starts a new one.
func (j *joiner) add(phonemes string) {
	n := len(j.out)
	if n == 0 || j.out[n-1].Ended {
		j.out = append(j.out, Sentence{Phonemes: phonemes})
	} else {
		if j.space && !strings.HasSuffix(j.out[n-1].Phonemes, " ") {
			j.out[n-1].Phonemes += " "
		}
		j.out[n-1].Phonemes += phonemes
	}
	j.space = false
}

// marks maps what can be typed after a word to the marks that Espeak returns.
var marks = map[rune]rune{
	'.': '.', '?': '?', '!': '!', ',': ',', ':': ':', ';': ';',
	'؟': '?', '۔': '.', '،': ',', '؛': ';',
	'。': '。', '।': '。', '॥': '。', '։': '。', '？': '？', '！': '！', '，': '，', '、': '，',
}

// leadingMark takes a mark from the start of text, together with quotation marks
// and brackets around it. It returns 0 when there is none.
func leadingMark(text string) (mark rune, rest string) {
	const closers = "\"'”’»)]"
	typed, size := utf8.DecodeRuneInString(strings.TrimLeft(text, closers))
	mark, ok := marks[typed]
	if !ok {
		return 0, text
	}
	rest = strings.TrimLeft(strings.TrimLeft(text, closers)[size:], closers)
	if next, _ := utf8.DecodeRuneInString(rest); typed < utf8.RuneSelf && (unicode.IsLetter(next) || unicode.IsDigit(next)) {
		return 0, text // inside a word or number, such as ".com"
	}
	return mark, rest
}

func endsSentence(mark rune) bool { return strings.ContainsRune(".?!。？！", mark) }

// StartEspeak makes espeak-ng ready. dataDir is core.LoadOptions.DataDir.
func StartEspeak(dataDir string) error {
	if dataDir != "" {
		dataDir = filepath.Join(dataDir, espeak.DataName)
	}
	if err := espeak.Init(dataDir); err != nil {
		return core.Userf(err, "The pronunciation data is missing or damaged. Install Teeter Totter again to repair it.")
	}
	return nil
}

// These espeak-ng clause ends carry a mark that Terminator.Mark leaves out, as
// Piper does.
const (
	endOfText       espeak.Terminator = 0x90028
	widePeriod      espeak.Terminator = 0x88028 // 。 and the danda ।
	wideQuestion    espeak.Terminator = 0x8A028
	wideExclamation espeak.Terminator = 0x8B02D
	wideComma       espeak.Terminator = 0x49014
)

// Espeak returns the sentences of text as Piper's own program makes them: IPA in
// NFD form without language flags, each clause followed by its mark, and a space
// after clauses that do not end the sentence.
//
// There is one difference. Where the text has a full-width or Indian mark, Piper
// leaves it out. Here it is kept as one of 。？！， so that the engine can decide.
func Espeak(voice, text string) ([]Sentence, error) {
	clauses, err := espeak.Phonemize(voice, norm.NFC.String(text), espeak.Options{})
	if err != nil {
		return nil, err
	}
	var out []Sentence
	open := false
	for _, c := range clauses {
		ipa := norm.NFD.String(espeak.StripLanguageFlags(c.IPA)) + clauseMark(c.Terminator)
		ends := c.Terminator.EndsSentence()
		if !ends {
			ipa += " "
		}
		if !open {
			out = append(out, Sentence{})
		}
		last := &out[len(out)-1]
		last.Phonemes += ipa
		last.Ended = ends && c.Terminator != endOfText
		open = !ends
	}
	return out, nil
}

func clauseMark(t espeak.Terminator) string {
	switch t {
	case widePeriod:
		return "。"
	case wideQuestion:
		return "？"
	case wideExclamation:
		return "！"
	case wideComma:
		return "，"
	}
	return t.Mark()
}

// CleanIPA tidies IPA that a person typed or copied from a dictionary: ordinary
// keys become the proper letters (' : g), and signs that have no sound of their
// own go (syllable dots, hyphens, ties, brackets and slashes). A full stop at the
// end of a word stays, because there it is a mark.
func CleanIPA(ipa string) string {
	runes := []rune(strings.TrimSpace(ipa))
	var b strings.Builder
	for i, r := range runes {
		switch r {
		case '/', '(', ')', '[', ']', '{', '}', '-', '|', '‿', '\u0361', '\u035C', '\u200D':
		case '.':
			if i+1 == len(runes) || unicode.IsSpace(runes[i+1]) {
				b.WriteRune(r)
			}
		case '\'', '’':
			b.WriteRune('ˈ')
		case ':':
			b.WriteRune('ː')
		case 'g':
			b.WriteRune('ɡ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
