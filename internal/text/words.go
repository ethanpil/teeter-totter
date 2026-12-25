package text

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// The list holds the words of the CMU Pronouncing Dictionary and SCOWL's
// American and British lists, and data/extra.txt. See data/LICENCE.txt and mkwords.go.
//
//go:embed data/words.txt.gz
var wordsFile []byte

// wordIndex is the sorted word list as one string, with the start of each
// word. It takes under 2 MB, a fraction of a map.
type wordIndex struct {
	text   string
	starts []uint32
}

var englishWords = sync.OnceValue(func() wordIndex {
	r, err := gzip.NewReader(bytes.NewReader(wordsFile))
	if err != nil {
		panic(fmt.Sprintf("text: built-in word list: %v", err))
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		panic(fmt.Sprintf("text: built-in word list: %v", err))
	}
	ix := wordIndex{text: string(raw), starts: make([]uint32, 0, bytes.Count(raw, []byte("\n")))}
	for at := 0; at < len(ix.text); at += strings.IndexByte(ix.text[at:], '\n') + 1 {
		ix.starts = append(ix.starts, uint32(at))
	}
	return ix
})

func (ix wordIndex) has(word string) bool {
	i, found := sort.Find(len(ix.starts), func(i int) int {
		from := int(ix.starts[i])
		to := len(ix.text)
		if i+1 < len(ix.starts) {
			to = int(ix.starts[i+1])
		}
		return strings.Compare(word, ix.text[from:to-1])
	})
	return found && i < len(ix.starts)
}

// isEnglishWord looks up a word in lower case, with or without "'s".
func isEnglishWord(word string) bool {
	if word == "a" || word == "i" { // the list starts at two letters
		return true
	}
	ix := englishWords()
	word = foldAccents(word)
	if ix.has(word) {
		return true
	}
	if stem, ok := strings.CutSuffix(word, "'s"); ok {
		return ix.has(stem)
	}
	return false
}

func foldAccents(s string) string {
	if isPlainASCII(s) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsMark(r) {
			return -1
		}
		return r
	}, norm.NFD.String(s))
}
