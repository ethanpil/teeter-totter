// Package arabic adds the vowel marks that written Arabic leaves out, so that
// espeak-ng can pronounce it.
//
// It runs the libtashkeel model and is a port of its Python version in
// piper1-gpl 1.9.2 (piper_tts/tashkeel).
// libtashkeel is Copyright (c) 2023 Musharraf, under the MIT licence.
package arabic

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/ethanpil/teeter-totter/internal/ort"
)

// The model numbers characters by their position here. 0 is padding, and every
// digit counts as '#'.
var letters = []rune("_ #!\"()-./:[]«»،؛؟ءآأؤإئابةتثجحخدذرزسشصضطظعغفقكلمنهوىي")

// groups are the marks that one letter can have, by the model's numbers. The
// model never answers with the last one.
var groups = []string{
	"", "", // padding, no mark
	"\u064B", "\u064C", "\u064D", "\u064E", "\u064F", "\u0650",
	"\u0651\u064B", "\u0651\u064C", "\u0651\u064D", "\u0651\u064E", "\u0651\u064F", "\u0651\u0650",
	"\u0652", "\u0651",
}

const (
	digit  = '#'
	noMark = 1
	shadda = "\u0651"
	// longest is how many characters the model can take at once.
	longest = 12000
)

// Vowels holds the loaded model.
type Vowels struct {
	model *ort.Session
}

// Open loads the libtashkeel model. ort.Init must have succeeded.
func Open(ctx context.Context, modelPath string, threads int) (*Vowels, error) {
	model, err := ort.Open(ctx, modelPath, ort.Options{
		Threads: threads,
		Inputs:  []string{"char_inputs", "diac_inputs", "input_lengths"},
		Outputs: []string{"predictions"},
	})
	if err != nil {
		return nil, err
	}
	return &Vowels{model}, nil
}

func (v *Vowels) Close() error { return v.model.Close() }

// Add returns text with marks. Marks that are already there are kept, and help
// the model with the letters around them.
func (v *Vowels) Add(ctx context.Context, text string) (string, error) {
	in := split(text)
	if len(in.chars) == 0 {
		return text, nil
	}
	if len(in.chars) > longest {
		return "", fmt.Errorf("arabic: %d characters are too many at once", len(in.chars))
	}
	marks, err := v.predict(ctx, in)
	if err != nil {
		return "", fmt.Errorf("adding Arabic vowel marks: %w", err)
	}
	return in.join(marks), nil
}

func (v *Vowels) predict(ctx context.Context, in input) ([]uint8, error) {
	n := int64(len(in.chars))
	chars, err1 := ort.Tensor(in.chars, 1, n)
	hints, err2 := ort.Tensor(in.hints, 1, n)
	length, err3 := ort.Tensor([]int64{n}, 1)
	defer ort.Free(chars, hints, length)
	if err := errors.Join(err1, err2, err3); err != nil {
		return nil, err
	}
	out := []ort.Value{nil}
	if err := v.model.Run(ctx, []ort.Value{chars, hints, length}, out); err != nil {
		return nil, err
	}
	defer ort.Free(out...)
	marks, err := ort.Data[uint8](out[0])
	if err != nil {
		return nil, err
	}
	if int64(len(marks)) != n {
		return nil, fmt.Errorf("got %d marks for %d characters", len(marks), n)
	}
	return slices.Clone(marks), nil
}

// input is a text as the model wants it.
type input struct {
	text         []rune // without marks
	index        []int  // of each rune of text in chars, or -1 when the model does not know it
	chars, hints []int64
}

func split(text string) input {
	var in input
	var typed string // marks after the last character
	finish := func() {
		if n := len(in.index); n > 0 && in.index[n-1] >= 0 {
			in.hints[in.index[n-1]] = hint(typed)
		}
		typed = ""
	}
	for _, r := range text {
		if isMark(r) {
			typed += string(r)
			continue
		}
		finish()
		in.text = append(in.text, r)
		id := letterID(r)
		if id < 0 {
			in.index = append(in.index, -1)
			continue
		}
		in.index = append(in.index, len(in.chars))
		in.chars = append(in.chars, int64(id))
		in.hints = append(in.hints, noMark)
	}
	finish()
	return in
}

// hint returns the number of a group of marks, whatever their order.
func hint(typed string) int64 {
	if strings.Contains(typed, shadda) {
		typed = shadda + strings.ReplaceAll(typed, shadda, "")
	}
	if i := slices.Index(groups, typed); i > noMark {
		return int64(i)
	}
	return noMark
}

func (in input) join(marks []uint8) string {
	var b strings.Builder
	for i, r := range in.text {
		b.WriteRune(r)
		k := in.index[i]
		if k < 0 {
			continue
		}
		mark := int(marks[k])
		if in.hints[k] != noMark {
			mark = int(in.hints[k])
		}
		if mark < len(groups) {
			b.WriteString(groups[mark])
		}
	}
	return b.String()
}

func isMark(r rune) bool { return r >= '\u064B' && r <= '\u0652' }

func letterID(r rune) int {
	if unicode.IsDigit(r) {
		r = digit
	}
	if r == letters[0] {
		return -1
	}
	return slices.Index(letters, r)
}
