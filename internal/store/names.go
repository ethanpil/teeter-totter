package store

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// maxName leaves room for " (123)" and an extension within the 255 bytes that
// file systems allow, and keeps paths short enough for old Windows programs.
const maxName = 150

var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|conin\$|conout\$|com[0-9¹²³]|lpt[0-9¹²³])( *\..*)?$`)

// IsReservedName reports whether Windows treats a file name as a device, with
// or without an extension.
func IsReservedName(name string) bool { return reserved.MatchString(name) }

// CleanName turns any text into a file name, without extension, that Windows,
// macOS and Linux all accept. The result can be empty.
func CleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case strings.ContainsRune(`<>:"/\|?*`, r), unicode.IsSpace(r):
			return ' '
		case !unicode.IsPrint(r) && !isJoiner(r), r == utf8.RuneError:
			return -1
		}
		return r
	}, s)
	s = norm.NFC.String(strings.Join(strings.Fields(s), " "))
	s = strings.TrimLeft(s, ". ")
	for len(s) > maxName {
		_, n := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-n]
	}
	s = strings.TrimRight(s, ". ")
	if IsReservedName(s) {
		s = "_" + s
	}
	return s
}

// CleanTitle tidies a typed name that is shown but never used as a file name:
// single spaces, no control characters, and every letter with its accents as one
// character. Names from a Mac have them apart, which looks the same.
func CleanTitle(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	return norm.NFC.String(strings.Join(strings.Fields(s), " "))
}

// isJoiner keeps the invisible marks that Persian and Indic spelling needs.
func isJoiner(r rune) bool { return r == '\u200c' || r == '\u200d' }
