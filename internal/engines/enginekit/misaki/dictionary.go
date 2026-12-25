package misaki

import (
	"bytes"
	"compress/gzip"
	"embed"
	"fmt"
	"io"
	"strings"
)

//go:generate go run mkdictionary.go -misaki $MISAKI/misaki/data -cmu $KITTEN/g2p/cmu_misaki_us.json

//go:embed data/*.txt.gz
var dictionaries embed.FS

// Columns of a dictionary line, best first.
const (
	gold   = iota // checked by people, with the roles of words said in two ways
	silver        // collected automatically
	cmu           // from CMUdict, small letters only (US)
)

// dictionary holds "word\tgold\tsilver\tcmu" lines sorted by word. Searching the
// text itself takes a few MB instead of the tens of MB a Go map would need.
type dictionary struct{ lines string }

// openDictionary loads the words of an accent: "en-us" or "en-gb".
func openDictionary(accent string) (*dictionary, error) {
	packed, err := dictionaries.ReadFile("data/" + accent + ".txt.gz")
	if err != nil {
		return nil, fmt.Errorf("misaki: %w", err)
	}
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, fmt.Errorf("misaki: %s: %w", accent, err)
	}
	var b strings.Builder
	if _, err := io.Copy(&b, z); err != nil {
		return nil, fmt.Errorf("misaki: %s: %w", accent, err)
	}
	return &dictionary{lines: b.String()}, nil
}

// column returns the sounds that a column has for exactly this spelling, or "".
func (d *dictionary) column(word string, col int) string {
	lo, hi := 0, len(d.lines) // both at the start of a line
	for lo < hi {
		mid := strings.LastIndexByte(d.lines[lo:(lo+hi)/2], '\n') + 1 + lo
		end := mid + strings.IndexByte(d.lines[mid:], '\n')
		key, columns, _ := strings.Cut(d.lines[mid:end], "\t")
		switch {
		case key < word:
			lo = end + 1
		case key > word:
			hi = mid
		default:
			for ; col > 0; col-- {
				_, columns, _ = strings.Cut(columns, "\t")
			}
			sounds, _, _ := strings.Cut(columns, "\t")
			return sounds
		}
	}
	return ""
}

// find is column for any capitalisation of the first letter: "Tea" is found
// under "tea", and "paris" under "Paris".
func (d *dictionary) find(word string, col int) string {
	if sounds := d.column(word, col); sounds != "" || len(word) < 2 {
		return sounds
	}
	small := strings.ToLower(word)
	capital := strings.ToUpper(small[:1]) + small[1:]
	switch word {
	case small:
		return d.column(capital, col)
	case capital:
		return d.column(small, col)
	}
	return ""
}

// role returns one way of saying a word. A column with a single way has no
// roles, and is returned as it is; ok is false when the role is missing.
func role(sounds, name string) (string, bool) {
	if !strings.Contains(sounds, "=") {
		return sounds, true
	}
	for part := range strings.SplitSeq(sounds, " ") {
		if key, value, _ := strings.Cut(part, "="); key == name {
			return value, true
		}
	}
	return "", false
}
