package chatterbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"unicode"
)

// endOfText stands at the end of every text.
const endOfText = 50256

// tokenizer splits text into the pieces of GPT-2. It works on bytes, so there is
// no text that it cannot take.
type tokenizer struct {
	ids   map[string]int64
	ranks map[[2]string]int // of two pieces that become one; the lowest goes first
	tags  map[string]int64  // "[laugh]" and others, which are one piece each
	bytes [256]string       // how a byte is written in the pieces
}

const maxTokenizerBytes = 16 << 20

func readTokenizer(file string) (*tokenizer, error) {
	st, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	if st.Size() > maxTokenizerBytes {
		return nil, errors.New("tokenizer.json is too large")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	t, err := parseTokenizer(b)
	if err != nil {
		return nil, fmt.Errorf("tokenizer.json: %w", err)
	}
	return t, nil
}

func parseTokenizer(b []byte) (*tokenizer, error) {
	var file struct {
		Added []struct {
			ID      int64  `json:"id"`
			Content string `json:"content"`
		} `json:"added_tokens"`
		Model struct {
			Vocab  map[string]int64 `json:"vocab"`
			Merges [][2]string      `json:"merges"`
		} `json:"model"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		return nil, err
	}
	t := &tokenizer{ids: file.Model.Vocab, ranks: map[[2]string]int{}, tags: map[string]int64{}, bytes: byteLetters()}
	for i, pair := range file.Model.Merges {
		if _, ok := t.ids[pair[0]+pair[1]]; !ok {
			return nil, fmt.Errorf("%q has no number", pair[0]+pair[1])
		}
		t.ranks[pair] = i
	}
	for _, letter := range t.bytes {
		if _, ok := t.ids[letter]; !ok {
			return nil, fmt.Errorf("%q has no number", letter)
		}
	}
	for _, a := range file.Added {
		if strings.HasPrefix(a.Content, "[") && strings.HasSuffix(a.Content, "]") {
			t.tags[a.Content] = a.ID
		}
	}
	return t, nil
}

// byteLetters gives every byte a letter that can be seen, as GPT-2 does: bytes
// that are printable in Latin-1 stay as they are, and the others follow after 255.
func byteLetters() [256]string {
	var out [256]string
	next := rune(256)
	for b := range out {
		if r := rune(b); r > ' ' && r < 0x7f || r > 0xa0 && r != 0xad {
			out[b] = string(r)
		} else {
			out[b] = string(next)
			next++
		}
	}
	return out
}

// split cuts text before and after every tag.
func (t *tokenizer) split(s string) []string {
	var out []string
	from := 0
	for i := 0; i < len(s); {
		end := strings.IndexByte(s[i:], ']') + 1
		if _, ok := t.tags[s[i:i+end]]; !ok {
			i++
			continue
		}
		if i > from {
			out = append(out, s[from:i])
		}
		out = append(out, s[i:i+end])
		i += end
		from = i
	}
	if from < len(s) {
		out = append(out, s[from:])
	}
	return out
}

var contractions = []string{"'s", "'t", "'re", "'ve", "'m", "'ll", "'d"}

// pretokenize cuts text into words, numbers and signs, each with the space before
// it. It does the same as the expression of GPT-2, which looks ahead and is
// therefore not possible in Go:
//
//	's|'t|'re|'ve|'m|'ll|'d| ?\p{L}+| ?\p{N}+| ?[^\s\p{L}\p{N}]+|\s+(?!\S)|\s+
func pretokenize(s string) []string {
	var out []string
	runes := []rune(s)
	for len(runes) > 0 {
		n := wordLength(runes)
		out = append(out, string(runes[:n]))
		runes = runes[n:]
	}
	return out
}

func wordLength(s []rune) int {
	for _, c := range contractions {
		if len(s) >= len(c) && string(s[:len(c)]) == c {
			return len(c)
		}
	}
	first := 0
	if s[0] == ' ' && len(s) > 1 && kindOf(s[1]) != spaces {
		first = 1
	}
	kind, end := kindOf(s[first]), first
	for end < len(s) && kindOf(s[end]) == kind {
		end++
	}
	if kind == spaces && end < len(s) && end > 1 {
		end-- // the last one belongs to the next word
	}
	return end
}

const (
	signs = iota
	spaces
	letters
	numbers
)

func kindOf(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return spaces
	case unicode.IsLetter(r):
		return letters
	case unicode.IsNumber(r):
		return numbers
	}
	return signs
}

// encode appends the numbers of a word to ids. It joins the two neighbours that
// come first in the list, again and again.
func (t *tokenizer) encode(ids []int64, word string) []int64 {
	pieces := make([]string, len(word))
	for i := range len(word) {
		pieces[i] = t.bytes[word[i]]
	}
	for {
		var pair [2]string
		best := math.MaxInt
		for i := range len(pieces) - 1 {
			next := [2]string{pieces[i], pieces[i+1]}
			if rank, ok := t.ranks[next]; ok && rank < best {
				pair, best = next, rank
			}
		}
		if best == math.MaxInt {
			break
		}
		pieces = join(pieces, pair)
	}
	for _, p := range pieces {
		ids = append(ids, t.ids[p])
	}
	return ids
}

// join replaces every occurrence of a pair by one piece.
func join(pieces []string, pair [2]string) []string {
	out := pieces[:0]
	for i := 0; i < len(pieces); i++ {
		if i+1 < len(pieces) && pieces[i] == pair[0] && pieces[i+1] == pair[1] {
			out = append(out, pair[0]+pair[1])
			i++
			continue
		}
		out = append(out, pieces[i])
	}
	return out
}
