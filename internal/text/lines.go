package text

import (
	"strings"
	"unicode"
)

// span of bytes in the source.
type extent struct{ from, to int }

// ending says what follows a piece of text; the larger, the longer the pause.
type ending int

const (
	endCut ending = iota // in the middle of a sentence
	endSentence
	endLine
	endParagraph
)

// piece is one sentence, or a part of one.
type piece struct {
	extent
	lineStart bool
	end       ending
	pause     float64 // typed pause after it, in seconds
}

// pieces cuts the source at typed pauses, lines and sentence ends. shade is
// the shadow of src. A pause with no text before it gives an empty piece.
func (l language) pieces(shade string, items []Item) []piece {
	var out []piece
	from := 0
	flush := func(to int) {
		out = append(out, l.block(shade, extent{from, to})...)
	}
	for _, it := range items {
		if it.Kind != KindPause {
			continue
		}
		flush(it.from)
		if len(out) == 0 {
			out = append(out, piece{extent: extent{it.from, it.from}})
		}
		out[len(out)-1].pause += ClampPause(it.Seconds)
		from = it.to
	}
	flush(len(shade))
	return out
}

// block cuts text without pauses into sentences.
func (l language) block(shade string, all extent) []piece {
	var out []piece
	for _, paragraph := range paragraphs(shade, all) {
		for _, line := range joinWrapped(shade, paragraph) {
			for at := line.from; at < line.to; {
				end := line.from + l.sentenceEnd(shade[line.from:line.to], at-line.from)
				p := piece{extent: extent{at, end}, lineStart: at == line.from, end: endSentence}
				at = end + blanks(shade[end:line.to])
				if at == line.to {
					p.end = endLine
				}
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			out[len(out)-1].end = endParagraph
		}
	}
	// Text that runs up to a pause or the end is not a finished line.
	if n := len(out); n > 0 && !strings.HasSuffix(strings.TrimRight(shade[:all.to], " \t"), "\n") && all.to < len(shade) {
		last := &out[n-1]
		last.end = endCut
		if closed(shade[last.from:last.to]) {
			last.end = endSentence
		}
	}
	return out
}

// closed reports whether s ends with sentence punctuation.
func closed(s string) bool {
	s = strings.TrimRightFunc(s, func(r rune) bool { return isBlank(r) || isCloser(r) })
	return endsSentence(lastRune(s))
}

// blanks measures white space at the start of s; tags are not skipped.
func blanks(s string) int {
	return len(s) - len(strings.TrimLeftFunc(s, unicode.IsSpace))
}

// paragraphs groups the lines of the text between blank lines. Extents are
// trimmed.
func paragraphs(s string, all extent) [][]extent {
	var out [][]extent
	var current []extent
	for at := all.from; at < all.to; {
		end := all.to
		if i := strings.IndexByte(s[at:all.to], '\n'); i >= 0 {
			end = at + i
		}
		if line := trimmed(s, extent{at, end}); line.from < line.to {
			current = append(current, line)
		} else if len(current) > 0 {
			out, current = append(out, current), nil
		}
		at = end + 1
	}
	if len(current) > 0 {
		out = append(out, current)
	}
	return out
}

func trimmed(s string, e extent) extent {
	e.from += blanks(s[e.from:e.to])
	e.to = e.from + len(strings.TrimRightFunc(s[e.from:e.to], unicode.IsSpace))
	return e
}

// Text files are often wrapped at about 70 characters. minWrap is the shortest
// line that counts as wrapped rather than ended.
const minWrap = 45

// joinWrapped puts lines back together that were only broken to fit a width,
// so that a sentence is not cut there. Real lines, as in a poem or a list,
// stay apart.
func joinWrapped(s string, lines []extent) []extent {
	if len(lines) < 2 {
		return lines
	}
	block := isWrappedBlock(s, lines)
	out := lines[:1:1]
	for _, next := range lines[1:] {
		last := &out[len(out)-1]
		if (block || continues(s, *last, next)) && lineMarks(s[next.from:next.to]) == 0 {
			last.to = next.to
		} else {
			out = append(out, next)
		}
	}
	return out
}

// continues reports whether next goes on with an unfinished sentence.
func continues(s string, line, next extent) bool {
	text := s[line.from:line.to]
	return next.from-line.from >= minWrap && !closed(text) && lastRune(text) != ':' &&
		unicode.IsLower(firstRune(s[next.from:next.to]))
}

// isWrappedBlock reports whether every line but the last was full: the first
// word of the next line would not have fitted.
func isWrappedBlock(s string, lines []extent) bool {
	width := 0
	for _, l := range lines {
		width = max(width, l.to-l.from)
	}
	if len(lines) < 3 || width < minWrap || width > 120 {
		return false
	}
	for i, l := range lines[:len(lines)-1] {
		next := s[lines[i+1].from:lines[i+1].to]
		word := strings.IndexFunc(next, unicode.IsSpace)
		if word < 0 {
			word = len(next)
		}
		if l.to-l.from+1+word <= width {
			return false
		}
	}
	return true
}
