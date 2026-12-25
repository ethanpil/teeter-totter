package misaki

import (
	"strings"
	"unicode/utf8"
)

// breaks are the places to cut at, best first; "" stands for any space.
var breaks = []string{".!?…", ",;:—", ""}

// Split cuts phonemes into parts of at most limit symbols: between sentences if
// it can, else at commas, else between words. Neighbours are put together again
// while they fit.
func Split(phonemes string, limit int) []string {
	var out []string
	size := 0
	for _, s := range cut(strings.TrimSpace(phonemes), limit, 0) {
		n := utf8.RuneCountInString(s)
		if len(out) > 0 && size+1+n <= limit {
			out[len(out)-1] += " " + s
			size += 1 + n
			continue
		}
		out, size = append(out, s), n
	}
	return out
}

func cut(s string, limit, level int) []string {
	switch {
	case s == "":
		return nil
	case utf8.RuneCountInString(s) <= limit:
		return []string{s}
	case level == len(breaks):
		return hardCut(s, limit)
	}
	var out []string
	from := 0
	for i := range s {
		if s[i] != ' ' || i == 0 {
			continue
		}
		before, _ := utf8.DecodeLastRuneInString(s[:i])
		if breaks[level] == "" || strings.ContainsRune(breaks[level], before) {
			out = append(out, cut(strings.TrimSpace(s[from:i]), limit, level+1)...)
			from = i
		}
	}
	return append(out, cut(strings.TrimSpace(s[from:]), limit, level+1)...)
}

func hardCut(s string, limit int) []string {
	c := []rune(s)
	var out []string
	for len(c) > limit {
		out, c = append(out, string(c[:limit])), c[limit:]
	}
	return append(out, string(c))
}
