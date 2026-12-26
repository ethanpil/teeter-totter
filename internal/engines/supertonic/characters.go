package supertonic

import (
	_ "embed"
	"slices"
	"strings"
	"unicode"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// characters says what the model has a number for: bit n stands for character n.
// It is made from unicode_indexer.json, which is only there after a download:
//
//	go run ./tools/supertoniccatalog -characters unicode_indexer.json
//
//go:embed characters.bin
var characters []byte

func hasNumber(r rune) bool {
	return int(r)/8 < len(characters) && characters[r/8]&(1<<(r%8)) != 0
}

// unspoken are writings whose letters are partly in the list, although the model
// speaks no language that is written with them.
var unspoken = []*unicode.RangeTable{unicode.Hebrew, unicode.Thai, unicode.Tamil, unicode.Telugu, unicode.Bopomofo, unicode.Yi}

// unsupported returns the characters, each once, that the model does not get or
// cannot say.
func unsupported(_ *core.ModelSpec, _ core.Choice, text string) []rune {
	var out []rune
	for _, r := range text {
		if !isSpace(r) && !readable(r) && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

func readable(r rune) bool {
	if isPicture(r) || unicode.In(r, unspoken...) {
		return false
	}
	plain := plainSymbols.Replace(letters(string(r)))
	return strings.ContainsFunc(plain, func(r rune) bool { return r == '@' || unicode.IsSpace(r) || hasNumber(r) })
}
