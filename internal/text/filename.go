package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	wordsInName = 6
	textInName  = 40 // characters
)

// AutoFilename makes a name for a clip, without extension, from the model, the
// voice and the first words of the text. The library takes out what file systems
// do not allow.
func AutoFilename(model, voice, src string) string {
	parts := make([]string, 0, 3)
	for _, p := range []string{model, voice, firstWords(src)} {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " - ")
}

// firstWords returns the start of the text without markup. It stops after a whole
// word, unless there are no spaces, as in Chinese.
func firstWords(src string) string {
	var words []string
	for _, it := range Parse(firstBytes(src, 2000), KnownTags(nil)) {
		switch it.Kind {
		case KindPhonetic:
			words = append(words, it.Word)
		case KindText:
			words = append(words, strings.Fields(cleanMarkup(cleanHidden(it.Source), true, false))...)
		}
	}
	name, count := "", 0
	for _, w := range words {
		if strings.IndexFunc(w, isWordRune) < 0 {
			continue
		}
		longer := strings.TrimSpace(name + " " + w)
		if count == wordsInName || count > 0 && utf8.RuneCountInString(longer) > textInName {
			break
		}
		name = longer
		count++
	}
	if utf8.RuneCountInString(name) > textInName {
		name = string([]rune(name)[:textInName])
	}
	return strings.TrimFunc(name, func(r rune) bool { return unicode.IsPunct(r) && r != ')' })
}

func firstBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
