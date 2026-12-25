package enginekit

import (
	"errors"
	"fmt"
	"math"
)

// BytePairs are the word pieces of GPT-2 and the models after it. They are made of
// bytes, so there is no text that they cannot take.
type BytePairs struct {
	ids   map[string]int64
	ranks map[[2]string]int // of two pieces that become one; the lowest goes first
	bytes [256]string       // how a byte is written in the pieces
}

// NewBytePairs takes "vocab" and "merges" of a tokenizer.json.
func NewBytePairs(ids map[string]int64, merges [][2]string) (*BytePairs, error) {
	p := &BytePairs{ids: ids, ranks: make(map[[2]string]int, len(merges)), bytes: byteLetters()}
	for _, letter := range p.bytes {
		if _, ok := ids[letter]; !ok {
			return nil, fmt.Errorf("%q has no number", letter)
		}
	}
	for i, pair := range merges {
		if _, ok := ids[pair[0]+pair[1]]; !ok {
			return nil, fmt.Errorf("%q has no number", pair[0]+pair[1])
		}
		p.ranks[pair] = i
	}
	if len(merges) == 0 {
		return nil, errors.New("there are no merges")
	}
	return p, nil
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

// Append adds the numbers of a word to ids. It joins the two neighbours that come
// first in the list, again and again.
func (p *BytePairs) Append(ids []int64, word string) []int64 {
	pieces := make([]string, len(word))
	for i := range len(word) {
		pieces[i] = p.bytes[word[i]]
	}
	for {
		var pair [2]string
		best := math.MaxInt
		for i := range len(pieces) - 1 {
			next := [2]string{pieces[i], pieces[i+1]}
			if rank, ok := p.ranks[next]; ok && rank < best {
				pair, best = next, rank
			}
		}
		if best == math.MaxInt {
			break
		}
		pieces = joinPair(pieces, pair)
	}
	for _, s := range pieces {
		ids = append(ids, p.ids[s])
	}
	return ids
}

// joinPair replaces every occurrence of a pair by one piece.
func joinPair(pieces []string, pair [2]string) []string {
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
