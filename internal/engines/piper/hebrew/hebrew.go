// Package hebrew turns Hebrew text into phonemes for Piper voices whose config
// says phoneme_type "hebrew".
//
// Hebrew is written without vowels. The Nakdimon model adds them as niqqud
// (points), and rules turn letters with points into IPA. Both parts are ported
// from piper1-gpl 1.9.2 (piper_tts/hebrew), which also prepared the text that the
// voice was trained on.
//
// What is different from piper1-gpl, and why:
//
//   - A word without phonemes leaves no gap. Upstream leaves two spaces, and the
//     voice says "lo" (no) for them, because upstream loses exactly that word.
//   - The vowel holam counts on every letter, not only on vav. Without it לֹא (no),
//     רֹאשׁ and the end of אֵיפֹה are lost.
//   - A consonant after a silent sheva is kept: park, not par.
//   - An a under a final guttural is said before it (ruach, not rucha), and kol
//     (all) has an o.
//   - A geresh makes the sounds of ג׳ (j) and צ׳ (ch), and ז׳ is z. Upstream drops
//     these letters, or ignores the mark if it is an ordinary apostrophe.
//   - Numbers become words. Upstream drops them.
//   - Words that already have niqqud are kept and only the others get it. Upstream
//     adds none as soon as one letter has a point.
//   - Text is divided into sentences, which upstream runs together.
//
// The first four were chosen by comparing transcripts of the voice's own speech.
// Other simplifications, such as the stress and vivjtamin, are kept, because the
// voice has learned to read them.
//
// Rules for the caller: use one space between words, none at the ends, and send no
// punctuation.
//
// Words in other alphabets are left out, as upstream does, and reported: the
// voice has learned only the 26 symbols that upstream makes.
package hebrew

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/ethanpil/teeter-totter/internal/ort"
)

// Frontend holds the loaded Nakdimon model.
type Frontend struct {
	model *ort.Session
}

// Sentence is a part of the text to be spoken in one run of the voice.
type Sentence struct {
	Text string // with niqqud, and numbers as words
	// Phonemes are keys of the voice's phoneme_id_map, without punctuation: the
	// voice was trained without it. Empty when there is nothing to say.
	Phonemes []string
	// Skipped lists the words that were left out completely or in part.
	Skipped []string
	// Ended tells that a full stop, question mark, exclamation mark or line break
	// closed the sentence. It can be false only for the last one.
	Ended bool
}

// Open loads the Nakdimon model.
func Open(ctx context.Context, modelPath string, threads int) (*Frontend, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := ort.Init(""); err != nil {
		return nil, err
	}
	model, err := ort.Open(ctx, modelPath, ort.Options{Threads: threads})
	if err != nil {
		return nil, err
	}
	if n := len(model.Inputs); n != 1 {
		return nil, errors.Join(fmt.Errorf("hebrew: %s has %d inputs, so it is not Nakdimon", modelPath, n), model.Close())
	}
	return &Frontend{model: model}, nil
}

func (f *Frontend) Close() error { return f.model.Close() }

// Phonemes prepares text for the voice.
func (f *Frontend) Phonemes(ctx context.Context, text string) ([]Sentence, error) {
	pointed, err := f.addNiqqud(ctx, clean(text))
	if err != nil {
		return nil, err
	}
	return sentences(expandNumbers(pointed)), nil
}

// addNiqqud adds points to the words that have none. The model sees the whole
// text, because the right vowels depend on the words around.
func (f *Frontend) addNiqqud(ctx context.Context, text string) (string, error) {
	if !slices.ContainsFunc(strings.Fields(text), needsNiqqud) {
		return text, nil
	}
	pointed, err := diacritize(ctx, f.model, text)
	if err != nil {
		return "", fmt.Errorf("adding niqqud: %w", err)
	}
	return keepNiqqud(text, pointed), nil
}

func needsNiqqud(word string) bool {
	return strings.ContainsFunc(word, isLetter) && !strings.ContainsFunc(word, isNiqqud)
}

// wordPattern matches what is between white space, as unicode.IsSpace has it.
var wordPattern = regexp.MustCompile(`[^\t-\r\p{Z}\x{85}]+`)

// keepNiqqud returns pointed with the words that had points in text put back.
// Both have the same words and the same white space.
func keepNiqqud(text, pointed string) string {
	own := wordPattern.FindAllString(text, -1)
	i := -1
	return wordPattern.ReplaceAllStringFunc(pointed, func(word string) string {
		if i++; strings.ContainsFunc(own[i], isNiqqud) {
			return own[i]
		}
		return word
	})
}

// clean splits letters that contain their points into letter and points, and
// removes cantillation marks and invisible characters such as direction marks.
func clean(text string) string {
	return strings.Map(func(c rune) rune {
		if c >= '\u0591' && c <= '\u05AF' || unicode.Is(unicode.Cf, c) {
			return -1
		}
		return c
	}, norm.NFC.String(text))
}

const (
	sentenceEnds = ".?!…׃"
	closers      = "\"'”’»)]"
)

// sentences divides text with niqqud at line breaks and after sentence ends.
func sentences(text string) []Sentence {
	var out []Sentence
	var words []string
	end := func(ended bool) {
		if len(words) > 0 {
			out = append(out, newSentence(words, ended))
			words = nil
		}
	}
	for line := range strings.Lines(text) {
		for word := range strings.FieldsSeq(line) {
			words = append(words, word)
			if strings.ContainsAny(lastRune(strings.TrimRight(word, closers)), sentenceEnds) {
				end(true)
			}
		}
		end(strings.HasSuffix(line, "\n"))
	}
	return out
}

func lastRune(s string) string {
	_, size := utf8.DecodeLastRuneInString(s)
	return s[len(s)-size:]
}

func newSentence(words []string, ended bool) Sentence {
	s := Sentence{Text: strings.Join(words, " "), Ended: ended}
	var spoken []string
	for _, w := range words {
		ipa := wordToIPA(w)
		if ipa != "" {
			spoken = append(spoken, ipa)
		}
		if strings.ContainsFunc(w, isUnsupported) || ipa == "" && strings.ContainsFunc(w, isLetter) {
			s.Skipped = append(s.Skipped, w)
		}
	}
	for _, c := range strings.Join(spoken, " ") {
		s.Phonemes = append(s.Phonemes, string(c))
	}
	return s
}

// Unsupported returns the characters of text that are left out, each once, in
// the order of the text. It does not need the model.
func Unsupported(text string) []rune {
	var out []rune
	for _, c := range expandNumbers(clean(text)) {
		if isUnsupported(c) && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// isUnsupported reports characters that stand for something people would say,
// unlike punctuation, which is silent anyway.
func isUnsupported(c rune) bool {
	return isForeignLetter(c) || unicode.IsNumber(c) || unicode.In(c, unicode.Sm, unicode.Sc, unicode.So) ||
		strings.ContainsRune("&@%", c)
}
