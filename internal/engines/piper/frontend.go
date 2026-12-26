package piper

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/engines/piper/arabic"
	"github.com/ethanpil/teeter-totter/internal/engines/piper/hebrew"
)

// frontend turns text into the phonemes that a voice was trained on.
type frontend interface {
	read(ctx context.Context, text string) (reading, error)
	Close() error
}

type reading struct {
	text      string // as it was read, for the Debug tab
	sentences []enginekit.Sentence
	skipped   []string // words that were left out
}

// readSpans is frontend.read for a whole section with typed IPA.
func readSpans(ctx context.Context, f frontend, spans []core.Span) (reading, error) {
	var all reading
	var texts []string
	sentences, err := enginekit.Join(spans, func(text string) ([]enginekit.Sentence, error) {
		r, err := f.read(ctx, text)
		texts = append(texts, r.text)
		all.skipped = append(all.skipped, r.skipped...)
		return r.sentences, err
	})
	if err != nil {
		return reading{}, err
	}
	all.sentences = sentences
	for _, s := range spans {
		if s.IPA != "" {
			all.text += "[" + s.Word + "](/" + s.IPA + "/)"
		} else if s.Text != "" {
			all.text += texts[0]
			texts = texts[1:]
		}
	}
	return all, nil
}

// espeakFrontend serves nearly all voices.
type espeakFrontend struct {
	voice  string
	vowels *arabic.Vowels // nil except for Arabic
}

func (f espeakFrontend) read(ctx context.Context, text string) (reading, error) {
	if f.vowels != nil {
		var err error
		if text, err = f.vowels.Add(ctx, text); err != nil {
			return reading{}, err
		}
	}
	sentences, err := enginekit.Espeak(f.voice, text)
	return reading{text: text, sentences: sentences}, err
}

func (f espeakFrontend) Close() error {
	if f.vowels == nil {
		return nil
	}
	return f.vowels.Close()
}

// hebrewFrontend adds the vowels that written Hebrew leaves out.
type hebrewFrontend struct{ *hebrew.Frontend }

func (f hebrewFrontend) read(ctx context.Context, text string) (reading, error) {
	sentences, err := f.Phonemes(ctx, text)
	if err != nil {
		return reading{}, err
	}
	var r reading
	var texts []string
	for _, s := range sentences {
		texts = append(texts, s.Text)
		r.skipped = append(r.skipped, s.Skipped...)
		r.sentences = append(r.sentences, enginekit.Sentence{Phonemes: strings.Join(s.Phonemes, ""), Ended: s.Ended})
	}
	r.text = strings.Join(texts, " ")
	return r, nil
}

// textFrontend is for voices that were trained on letters instead of sounds.
// They know only small letters. The description of such a voice lists them in its
// option "letters".
type textFrontend struct{}

var typedForms = strings.NewReplacer("’", "'", "ʼ", "'", "–", "—", "…", ".")

func (textFrontend) read(_ context.Context, text string) (reading, error) {
	text = smallLetters(text)
	return reading{text: text, sentences: splitSentences(norm.NFD.String(text))}, nil
}

func smallLetters(text string) string { return typedForms.Replace(strings.ToLower(text)) }

// notIn returns the characters of text, each once, that a voice with these letters
// leaves out although people would say them.
func notIn(letters, text string) []rune {
	var out []rune
	for _, r := range text {
		said := unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsSymbol(r) || strings.ContainsRune("%&@#§", r)
		if said && !slices.Contains(out, r) && strings.ContainsFunc(norm.NFD.String(smallLetters(string(r))), func(r rune) bool {
			return !strings.ContainsRune(letters, r)
		}) {
			out = append(out, r)
		}
	}
	return out
}

func (textFrontend) Close() error { return nil }

// splitSentences cuts text at line breaks and at a space after . ? or !
func splitSentences(text string) []enginekit.Sentence {
	var out []enginekit.Sentence
	for line := range strings.Lines(text) {
		words := strings.Fields(line)
		start := 0
		for i, w := range words {
			marked := strings.ContainsAny(w[len(w)-1:], ".?!")
			if marked || i == len(words)-1 {
				out = append(out, enginekit.Sentence{
					Phonemes: strings.Join(words[start:i+1], " "),
					Ended:    marked || strings.HasSuffix(line, "\n"),
				})
				start = i + 1
			}
		}
	}
	return out
}

func hasLetter(s string) bool { return strings.ContainsFunc(s, unicode.IsLetter) }
