package text

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// wordList is the personal pronunciation list, grouped by first letter so that
// a long list does not slow down every word.
type wordList map[rune][]core.Pronunciation

func newWordList(all []core.Pronunciation, l language) wordList {
	list := wordList{}
	for _, p := range all {
		p.Word = strings.TrimSpace(cleanHidden(p.Word))
		p.Say, p.IPA = strings.TrimSpace(p.Say), strings.TrimSpace(p.IPA)
		if p.Word == "" || p.Say == "" && p.IPA == "" || !l.fits(p.Language) {
			continue
		}
		key := unicode.ToLower(firstRune(p.Word))
		list[key] = append(list[key], p)
	}
	for _, group := range list { // "New York" wins over "New"
		slices.SortStableFunc(group, func(a, b core.Pronunciation) int { return len(b.Word) - len(a.Word) })
	}
	return list
}

// each walks through s. For every listed word it calls found with the text
// before it, the entry and the word as written; the last call has no entry.
func (w wordList) each(s string, found func(plain string, entry *core.Pronunciation, word string)) {
	from := 0
	if len(w) > 0 {
		before := rune(0)
		for i := 0; i < len(s); {
			r, n := utf8.DecodeRuneInString(s[i:])
			if !isWordRune(before) || !isWordRune(r) || isWide(r) {
				if entry, m := w.match(s[i:], r); entry != nil {
					found(s[from:i], entry, s[i:i+m])
					i += m
					from = i
					before = lastRune(s[:i])
					continue
				}
			}
			before = r
			i += n
		}
	}
	found(s[from:], nil, "")
}

func (w wordList) match(s string, first rune) (entry *core.Pronunciation, n int) {
	group := w[unicode.ToLower(first)]
	for i := range group {
		if n := matchWord(s, group[i].Word); n > 0 {
			return &group[i], n
		}
	}
	return nil, 0
}

// matchWord returns the length of word at the start of s, or 0. Case only
// matters for words listed in capitals: "US" must not change "us". The kind of
// apostrophe never does.
func matchWord(s, word string) int {
	exact := len(word) > 1 && word == strings.ToUpper(word) && word != strings.ToLower(word)
	i := 0
	for _, want := range word {
		r, n := utf8.DecodeRuneInString(s[i:])
		r, want = plainApostrophe(r), plainApostrophe(want)
		if n == 0 || r != want && (exact || unicode.ToLower(r) != unicode.ToLower(want)) {
			return 0
		}
		i += n
	}
	end := lastRune(word)
	if isWordRune(end) && !isWide(end) && isWordRune(firstRune(s[i:])) {
		return 0
	}
	return i
}

func plainApostrophe(r rune) rune {
	switch r {
	case '’', '‘', 'ʼ':
		return '\''
	}
	return r
}
