package qwen

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
)

// tokenizer turns text into the numbers that the model knows. Its special numbers,
// such as the one for <|im_end|>, are not among those that it gives: whoever types
// "<|im_end|>" gets these ten characters.
type tokenizer struct{ pieces *enginekit.BytePairs }

const maxTokenizerBytes = 32 << 20

func readTokenizer(file string) (tokenizer, error) {
	st, err := os.Stat(file)
	if err != nil {
		return tokenizer{}, err
	}
	if st.Size() > maxTokenizerBytes {
		return tokenizer{}, errors.New("tokenizer.json is too large")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return tokenizer{}, err
	}
	var content struct {
		Model struct {
			Vocab  map[string]int64 `json:"vocab"`
			Merges [][2]string      `json:"merges"`
		} `json:"model"`
	}
	if err := json.Unmarshal(b, &content); err != nil {
		return tokenizer{}, fmt.Errorf("tokenizer.json: %w", err)
	}
	pieces, err := enginekit.NewBytePairs(content.Model.Vocab, content.Model.Merges)
	if err != nil {
		return tokenizer{}, fmt.Errorf("tokenizer.json: %w", err)
	}
	return tokenizer{pieces}, nil
}

func (t tokenizer) encode(s string) []int64 {
	var ids []int64
	for _, word := range words(norm.NFC.String(s)) {
		ids = t.pieces.Append(ids, word)
	}
	return ids
}

// words cuts text into words, digits, signs and blanks. It does the same as the
// expression of the makers, which looks ahead and is therefore not possible in Go:
//
//	(?i:'s|'t|'re|'ve|'m|'ll|'d)|[^\r\n\p{L}\p{N}]?\p{L}+|\p{N}|
//	 ?[^\s\p{L}\p{N}]+[\r\n]*|\s*[\r\n]+|\s+(?!\S)|\s+
func words(s string) []string {
	var out []string
	for rest := []rune(s); len(rest) > 0; {
		n := wordLength(rest)
		out = append(out, string(rest[:n]))
		rest = rest[n:]
	}
	return out
}

var contractions = []string{"'s", "'t", "'re", "'ve", "'m", "'ll", "'d"}

func wordLength(s []rune) int {
	for _, c := range contractions {
		if len(s) >= len(c) && strings.EqualFold(string(s[:len(c)]), c) {
			return len(c)
		}
	}
	if unicode.IsNumber(s[0]) {
		return 1
	}
	first := 0
	if !unicode.IsLetter(s[0]) && !isNewline(s[0]) {
		first = 1 // a blank or a sign belongs to the word after it
	}
	if end := skip(s, first, unicode.IsLetter); end > first {
		return end
	}
	first = 0
	if s[0] == ' ' {
		first = 1
	}
	if end := skip(s, first, isSign); end > first {
		return skip(s, end, isNewline)
	}
	blanks := skip(s, 0, unicode.IsSpace)
	for end := blanks; end > 0; end-- {
		if isNewline(s[end-1]) {
			return end
		}
	}
	if blanks < len(s) && blanks > 1 {
		return blanks - 1 // the last one belongs to the next word
	}
	return blanks
}

// skip returns the end of the runes from a position on that are of one kind.
func skip(s []rune, from int, kind func(rune) bool) int {
	for from < len(s) && kind(s[from]) {
		from++
	}
	return from
}

func isNewline(r rune) bool { return r == '\r' || r == '\n' }

func isSign(r rune) bool { return !unicode.IsSpace(r) && !unicode.IsLetter(r) && !unicode.IsNumber(r) }
