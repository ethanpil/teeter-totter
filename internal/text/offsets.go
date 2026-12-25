package text

import "unicode/utf8"

const markEvery = 256

// offsets converts byte positions to UTF-16 positions. It keeps one mark per
// markEvery bytes, so a lookup only counts a short stretch.
type offsets struct {
	src   string
	marks []int // UTF-16 position at the start of each stretch
}

func newOffsets(src string) *offsets {
	o := &offsets{src: src, marks: make([]int, 0, len(src)/markEvery+1)}
	pos, next := 0, 0
	for i, r := range src {
		for ; next <= i; next += markEvery {
			o.marks = append(o.marks, pos)
		}
		pos += utf16Len(r)
	}
	for ; next <= len(src); next += markEvery {
		o.marks = append(o.marks, pos)
	}
	return o
}

// at returns the UTF-16 position of byte b, which must be the start of a rune.
func (o *offsets) at(b int) int {
	m := b / markEvery
	from := m * markEvery
	pos := o.marks[m]
	// A mark can fall inside a rune, whose units were counted before the mark.
	for from < b && !utf8.RuneStart(o.src[from]) {
		from++
	}
	for _, r := range o.src[from:b] {
		pos += utf16Len(r)
	}
	return pos
}

func utf16Len(r rune) int {
	if r > 0xFFFF {
		return 2
	}
	return 1
}
