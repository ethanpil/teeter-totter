// Package misaki turns text into the phonetic alphabet of hexgrad/misaki, which
// Kokoro 82M and Kitten TTS 2 were both trained with: IPA with single letters
// for sounds such as "A" in "cake". English comes from dictionaries, and every
// other language from espeak-ng.
package misaki

import (
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// Accents of English. They are also names of espeak-ng voices, like every other
// language that New takes.
const (
	accentUS = "en-us"
	accentGB = "en-gb"
)

// Phonemizer writes text in one language as sounds. espeak.Init must have
// succeeded. Use it from one goroutine at a time.
type Phonemizer struct {
	alphabet *Alphabet
	g2p      interface {
		phonemes([]core.Span) (sounds string, guessed []string, err error)
	}
}

// New prepares a language, named as espeak-ng does: "en-us", "en-gb", "fr"...
func New(language string, a *Alphabet) (*Phonemizer, error) {
	p := &Phonemizer{alphabet: a}
	switch language {
	case accentUS, accentGB:
		g2p, err := newEnglish(language == accentGB)
		if err != nil {
			return nil, err
		}
		p.g2p = g2p
	default:
		p.g2p = &foreign{voice: language}
	}
	return p, nil
}

// Result is a section written as sounds.
type Result struct {
	Phonemes string   // only symbols of the alphabet
	Guessed  []string // words in no dictionary, said by spelling rules
	Dropped  string   // sounds that the model has no symbol for
}

// Phonemes writes spans as sounds. Tags are skipped.
func (p *Phonemizer) Phonemes(spans []core.Span) (Result, error) {
	sounds, guessed, err := p.g2p.phonemes(spans)
	if err != nil {
		return Result{}, err
	}
	var kept, dropped strings.Builder
	for _, c := range p.alphabet.fold.apply(sounds) {
		if c == '\n' || c == '\t' || c == '\r' {
			c = ' '
		}
		if _, ok := p.alphabet.ids[c]; ok {
			kept.WriteRune(c)
		} else if !strings.ContainsRune(dropped.String(), c) {
			dropped.WriteRune(c)
		}
	}
	slices.Sort(guessed)
	return Result{
		Phonemes: strings.Join(strings.Fields(kept.String()), " "),
		Guessed:  slices.Compact(guessed),
		Dropped:  dropped.String(),
	}, nil
}
