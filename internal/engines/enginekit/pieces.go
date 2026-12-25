package enginekit

import (
	"slices"
	"unicode/utf8"
)

// Pieces are the parts of words that a "unigram" tokenizer knows, such as the
// ones of SentencePiece. Each has a number and a score. S is the type that the
// makers of the tokenizer add scores up in, because it decides near ties.
type Pieces[S float32 | float64] struct {
	pieces  map[string]scored[S]
	longest int // in bytes
	lowest  S
}

type scored[S float32 | float64] struct {
	id    int
	score S
}

// Piece is a stretch of a text. ID is -1 for a character that has no piece.
type Piece struct {
	ID   int
	Text string
}

func (p *Pieces[S]) Add(text string, id int, score S) {
	if p.pieces == nil {
		p.pieces = map[string]scored[S]{}
	}
	p.pieces[text] = scored[S]{id, score}
	p.longest = max(p.longest, len(text))
	p.lowest = min(p.lowest, score)
}

func (p *Pieces[S]) Len() int { return len(p.pieces) }

func (p *Pieces[S]) Has(text string) bool {
	_, ok := p.pieces[text]
	return ok
}

// Split finds the split of a text with the best sum of scores. On a tie the one
// found first wins, trying short pieces before long ones, as SentencePiece does.
func (p *Pieces[S]) Split(text string) []Piece {
	type step struct {
		score S
		from  int // -1 = not reached
		id    int
	}
	best := make([]step, len(text)+1)
	for i := 1; i < len(best); i++ {
		best[i].from = -1
	}
	offer := func(from, to, id int, score S) {
		if score += best[from].score; best[to].from < 0 || score > best[to].score {
			best[to] = step{score, from, id}
		}
	}
	for i := range text {
		_, size := utf8.DecodeRuneInString(text[i:])
		if !p.Has(text[i : i+size]) {
			offer(i, i+size, -1, p.lowest-10) // what SentencePiece takes off
		}
		for n := 1; n <= min(p.longest, len(text)-i); n++ {
			if known, ok := p.pieces[text[i:i+n]]; ok {
				offer(i, i+n, known.id, known.score)
			}
		}
	}
	var out []Piece // from the last to the first
	for i := len(text); i > 0; i = best[i].from {
		out = append(out, Piece{best[i].id, text[best[i].from:i]})
	}
	slices.Reverse(out)
	return out
}
