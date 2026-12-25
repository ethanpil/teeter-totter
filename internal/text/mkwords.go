//go:build ignore

// Mkwords makes data/words.txt.gz, the English word list of this package.
//
//	go run mkwords.go cmudict.dict american-english british-english data/extra.txt
//
// The first file is the CMU Pronouncing Dictionary, the others are lists with
// one word per line: those of Debian's wamerican and wbritish, and our own list
// of common words that both lack.
package main

import (
	"bufio"
	"compress/gzip"
	"io"
	"log"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var (
	variant = regexp.MustCompile(`\(\d+\)$`)
	stress  = regexp.MustCompile(`\d`)
	word    = regexp.MustCompile(`^'?[a-z]+(?:'[a-z]+)*'?$`)
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal("usage: go run mkwords.go cmudict.dict [word list ...]")
	}
	words := map[string]bool{}
	eachLine(os.Args[1], func(line string) {
		line, _, _ = strings.Cut(line, "#")
		f := strings.Fields(line)
		if len(f) == 0 {
			return
		}
		if w := variant.ReplaceAllString(f[0], ""); !isSpelledOut(w, f[1:]) {
			words[w] = true
		}
	})
	for _, name := range os.Args[2:] {
		eachLine(name, func(line string) {
			if len(line) < 2 || line != strings.ToUpper(line) { // not an abbreviation
				words[fold(line)] = true
			}
		})
	}
	maps.DeleteFunc(words, func(w string, _ bool) bool { return len(w) < 2 || !word.MatchString(w) })
	maps.DeleteFunc(words, func(w string, _ bool) bool {
		base, possessive := strings.CutSuffix(w, "'s")
		return possessive && words[base]
	})
	list := slices.Sorted(maps.Keys(words))
	if err := write("data/words.txt.gz", strings.Join(list, "\n")+"\n"); err != nil {
		log.Fatal(err)
	}
	log.Printf("%d words", len(list))
}

// isSpelledOut reports entries read letter by letter, such as fbi. They are
// abbreviations, not words.
func isSpelledOut(w string, sounds []string) bool {
	var letters []string
	for _, r := range w {
		if unicode.IsLetter(r) {
			letters = append(letters, letterSounds[r])
		}
	}
	return len(w) > 1 && strings.Join(letters, " ") == stress.ReplaceAllString(strings.Join(sounds, " "), "")
}

var letterSounds = map[rune]string{
	'a': "EY", 'b': "B IY", 'c': "S IY", 'd': "D IY", 'e': "IY", 'f': "EH F", 'g': "JH IY", 'h': "EY CH", 'i': "AY",
	'j': "JH EY", 'k': "K EY", 'l': "EH L", 'm': "EH M", 'n': "EH N", 'o': "OW", 'p': "P IY", 'q': "K Y UW",
	'r': "AA R", 's': "EH S", 't': "T IY", 'u': "Y UW", 'v': "V IY", 'w': "D AH B AH L Y UW", 'x': "EH K S",
	'y': "W AY", 'z': "Z IY",
}

// fold drops accents and capitals.
func fold(w string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsMark(r) {
			return -1
		}
		return r
	}, norm.NFD.String(w)))
}

func eachLine(name string, do func(line string)) {
	f, err := os.Open(name)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		do(strings.TrimSpace(lines.Text()))
	}
	if err := lines.Err(); err != nil {
		log.Fatal(err)
	}
}

func write(name, text string) error {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(z, text); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	return f.Close()
}
