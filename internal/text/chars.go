package text

import (
	"unicode"
	"unicode/utf8"
)

const (
	zeroWidthNonJoiner = '\u200C'
	zeroWidthJoiner    = '\u200D'
	replacementChar    = '\uFFFD'
)

// isHidden reports characters that take no space on screen. They arrive with
// text pasted from web pages and documents, and break words for a model.
func isHidden(r rune) bool {
	switch {
	case r < 0x20:
		return r != '\n' && r != '\t' && r != '\r'
	case r < 0x7F:
		return false
	case r <= 0x9F: // delete and the C1 controls
		return true
	}
	switch r {
	case 0xAD, 0x34F, 0x61C, 0x180E, 0xFEFF:
		return true
	}
	return r >= 0x200B && r <= 0x200F || r >= 0x202A && r <= 0x202E || r >= 0x2060 && r <= 0x206F ||
		r >= 0xFFF9 && r <= 0xFFFB || r >= 0xFE00 && r <= 0xFE0F || r >= 0xE0000 && r <= 0xE0FFF
}

// isJoinerInWord reports the two joiners that Persian and the Indic scripts
// need inside words; before is the character to their left.
func isJoinerInWord(r, before rune) bool {
	return (r == zeroWidthNonJoiner || r == zeroWidthJoiner) &&
		before >= 0x600 && before < 0x2000 && (unicode.IsLetter(before) || unicode.IsMark(before))
}

// isEmoji reports pictures, including the simple ones such as stars and hearts.
func isEmoji(r rune) bool {
	switch {
	case r < 0x2300:
		return r == 0x20E3 // the box around a keycap digit
	case r >= 0x266D && r <= 0x266F: // flat, natural and sharp are music, not pictures
		return false
	case r >= 0x2600 && r <= 0x27BF, r >= 0x1F000 && r <= 0x1FAFF:
		return true
	case r >= 0x23E9 && r <= 0x23FA, r >= 0x2B00 && r <= 0x2BFF:
		return true
	}
	return r == 0x231A || r == 0x231B || r == 0x2328
}

// isEmojiPart reports characters that only modify the emoji before them.
func isEmojiPart(r rune) bool {
	return r == zeroWidthJoiner || r >= 0xFE00 && r <= 0xFE0F || r >= 0xE0020 && r <= 0xE007F
}

func isWordRune(r rune) bool {
	if r < utf8.RuneSelf {
		return isASCIILetter(byte(r)) || isDigit(byte(r))
	}
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r)
}

func isDigit(c byte) bool       { return c >= '0' && c <= '9' }
func isUpper(c byte) bool       { return c >= 'A' && c <= 'Z' }
func isASCIILetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// isWide reports the scripts that are written without spaces between words.
func isWide(r rune) bool {
	return r >= 0x2E80 && (unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) ||
		r >= 0x3000 && r <= 0x303F || r >= 0xFF00 && r <= 0xFF65)
}

// isUnspaced also counts the South-East Asian scripts without word spaces.
func isUnspaced(r rune) bool {
	return isWide(r) || r >= 0xE00 && r <= 0xEFF || r >= 0x1000 && r <= 0x109F || r >= 0x1780 && r <= 0x17FF
}

func isOpener(r rune) bool {
	switch r {
	case '"', '\'', '(', '[', '{', '“', '‘', '„', '‚', '«', '‹', '¿', '¡', '「', '『', '（', '【', '《', '〈':
		return true
	}
	return false
}

func isCloser(r rune) bool {
	switch r {
	case '"', '\'', ')', ']', '}', '”', '’', '“', '»', '›', '」', '』', '）', '】', '》', '〉', '*', '_':
		return true
	}
	return false
}

// endsSentence reports full stops and their relatives in every script we know.
func endsSentence(r rune) bool {
	return r == '.' || r == '!' || r == '?' || r == '…' || endsWithoutSpace(r)
}

// endsWithoutSpace reports sentence marks that need no space after them.
func endsWithoutSpace(r rune) bool {
	switch r {
	case '。', '！', '？', '｡', '．', '।', '॥', '؟', '۔', '።', '፧', '։', '‼', '⁇', '⁈', '⁉':
		return true
	}
	return false
}

// isPause reports marks inside a sentence where a voice may breathe.
func isPause(r rune) bool {
	switch r {
	case ',', ';', ':', '—', '–', '，', '、', '；', '：', '،', '؛', '፣', '､':
		return true
	}
	return false
}

func firstRune(s string) rune {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return 0
	}
	return r
}

func lastRune(s string) rune {
	r, n := utf8.DecodeLastRuneInString(s)
	if n == 0 {
		return 0
	}
	return r
}
