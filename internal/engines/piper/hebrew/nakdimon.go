package hebrew

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/ethanpil/teeter-totter/internal/ort"
)

// Nakdimon adds niqqud: for every character it chooses one dagesh, one shin dot
// and one vowel point. The tables follow piper_tts/hebrew/__init__.py, which took
// them from Nakdimon: https://github.com/elazarg/nakdimon, copyright 2022 Elazar
// Gershuni, MIT licence.

const (
	nothing = 0        // class of characters that take no mark
	rafe    = '\u05BF' // class of letters that could have a mark but have none
)

var (
	// Classes of the three outputs. Rafe is never written.
	vowelClass = []rune{nothing, rafe,
		'\u05B0', '\u05B1', '\u05B2', '\u05B3', '\u05B4', '\u05B5', '\u05B6', '\u05B7',
		'\u05B8', '\u05B9', '\u05BA', '\u05BB', '\u05BC', '\u05B7'}
	dageshClass = []rune{nothing, rafe, '\u05BC'}
	shinClass   = []rune{nothing, rafe, '\u05C1', '\u05C2'}
)

const (
	canDagesh = "בגדהוזטיכלמנספצקשתךף"
	canVowel  = "אבגדהוזחטיכלמנסעפצקרשתךן"
	canShin   = "ש"

	inputPunctuation = " !\"'(),-.:;?"
)

// Input numbers: 1 to 3 are the special tokens, then punctuation, then letters.
const (
	yiddishID = iota + 1
	otherID
	digitID
	punctuationID
	letterID = punctuationID + len(inputPunctuation)
)

// inputID returns the model's number for a character.
func inputID(c rune) int {
	switch {
	case c == '\n' || c == '\t':
		c = ' '
	case strings.ContainsRune("־‒–—―−", c):
		c = '-'
	case c == '[':
		c = '('
	case c == ']':
		c = ')'
	case strings.ContainsRune("´‘’׳", c): // upstream forgot the Hebrew geresh
		c = '\''
	case strings.ContainsRune("“”״", c):
		c = '"'
	case c == '…':
		c = ','
	}
	switch {
	case isLetter(c):
		return letterID + int(c-'א')
	case strings.ContainsRune(inputPunctuation, c):
		return punctuationID + strings.IndexRune(inputPunctuation, c)
	case unicode.IsDigit(c):
		return digitID
	case strings.ContainsRune("ײװױ", c):
		return yiddishID
	}
	return otherID
}

// diacritize returns text with the niqqud that the model gives it. Points that
// are already there are replaced.
func diacritize(ctx context.Context, model *ort.Session, text string) (string, error) {
	letters := []rune(removeNiqqud(text))
	if len(letters) == 0 {
		return "", nil
	}
	ids := make([]float32, len(letters)) // this copy of the model takes floats
	for i, c := range letters {
		ids[i] = float32(inputID(c))
	}
	in, err := ort.Tensor(ids, 1, int64(len(ids)))
	if err != nil {
		return "", err
	}
	defer ort.Free(in)
	res, err := model.RunNamed(ctx, map[string]ort.Value{model.Inputs[0].Name: in})
	if err != nil {
		return "", err
	}
	defer res.Free()
	vowels, err := choices(res, "N", vowelClass, len(letters))
	if err != nil {
		return "", err
	}
	dageshes, err := choices(res, "D", dageshClass, len(letters))
	if err != nil {
		return "", err
	}
	shins, err := choices(res, "S", shinClass, len(letters))
	if err != nil {
		return "", err
	}
	return addMarks(letters, dageshes, shins, vowels), nil
}

// choices returns the most likely mark for each of n characters.
func choices(res ort.Results, output string, classes []rune, n int) ([]rune, error) {
	scores, err := res.Floats(output)
	if err != nil {
		return nil, err
	}
	if len(scores) != n*len(classes) {
		return nil, fmt.Errorf("hebrew: output %s has %d numbers for %d characters, want %d", output, len(scores), n, n*len(classes))
	}
	marks := make([]rune, n)
	for i := range marks {
		row := scores[i*len(classes):][:len(classes)]
		best := 0
		for k, s := range row {
			if s > row[best] {
				best = k
			}
		}
		marks[i] = classes[best]
	}
	return marks, nil
}

func addMarks(letters, dageshes, shins, vowels []rune) string {
	var b strings.Builder
	add := func(can string, letter, mark rune) {
		if mark != nothing && mark != rafe && strings.ContainsRune(can, letter) {
			b.WriteRune(mark)
		}
	}
	for i, c := range letters {
		b.WriteRune(c)
		add(canDagesh, c, dageshes[i])
		add(canShin, c, shins[i])
		add(canVowel, c, vowels[i])
	}
	return b.String()
}

func isLetter(c rune) bool { return c >= 'א' && c <= 'ת' }

// isNiqqud reports whether c is one of the marks that the model writes.
func isNiqqud(c rune) bool {
	return c >= '\u05B0' && c <= '\u05BC' || c == rafe || c == '\u05C1' || c == '\u05C2' || c == '\u05C7'
}

func removeNiqqud(text string) string {
	return strings.Map(func(c rune) rune {
		if isNiqqud(c) {
			return -1
		}
		return c
	}, text)
}
