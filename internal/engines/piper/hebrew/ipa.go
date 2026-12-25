package hebrew

import (
	"slices"
	"strings"
	"unicode"
)

// Marks, by their Unicode names.
const (
	sheva       = '\u05B0'
	hatafSegol  = '\u05B1'
	hatafPatah  = '\u05B2'
	hatafQamats = '\u05B3'
	hiriq       = '\u05B4'
	tsere       = '\u05B5'
	segol       = '\u05B6'
	patah       = '\u05B7'
	qamats      = '\u05B8'
	holam       = '\u05B9'
	holamHaser  = '\u05BA'
	qubuts      = '\u05BB'
	dagesh      = '\u05BC'
	sinDot      = '\u05C2'
	qamatsQatan = '\u05C7'
	geresh      = '\u05F3'
)

const (
	stress  = "ˈ"
	glottal = "ʔ"
	schwa   = "ə" // a sheva that is not resolved yet
	vowels  = "aeiou"
)

// glyph is a letter with its marks.
type glyph struct {
	letter rune
	marks  string
	sound  string // set when the letter does not have its usual sound
}

func (g glyph) has(mark rune) bool { return strings.ContainsRune(g.marks, mark) }

// segment is roughly a syllable.
type segment struct {
	onset, nucleus, coda string
	dagesh               bool // the consonant of an unresolved sheva has a dagesh
}

func (s segment) String() string { return s.onset + s.nucleus + s.coda }

// wordToIPA follows piper_tts/hebrew/hebrew_ipa.py for one word with niqqud.
// The voice learned from those rules, so simplifications of Hebrew in them (such
// as the stress) are kept. The package comment lists what is different.
func wordToIPA(word string) string {
	letters, furtive := splitFurtivePatah(readKol(joinGeresh(glyphs(word))))
	return dropGlottals(addStress(resolveSheva(segments(letters)), furtive))
}

func glyphs(word string) []glyph {
	var out []glyph
	for _, c := range word {
		if !unicode.Is(unicode.Mn, c) {
			out = append(out, glyph{letter: c})
		} else if len(out) > 0 {
			out[len(out)-1].marks += string(c)
		}
	}
	return out
}

// foreign holds letters that a geresh turns into a sound Hebrew does not have.
// Zayin is not here: the voice never learned ʒ alone, and a plain z is clearer.
var foreign = map[rune]string{'ג': "dʒ", 'צ': "tʃ", 'ץ': "tʃ"}

// joinGeresh gives a letter with a geresh its foreign sound. An apostrophe that
// closes a quoted word, as in 'דג', is not a geresh.
func joinGeresh(in []glyph) []glyph {
	var out []glyph
	quoted := false
	for i, g := range in {
		if isGeresh(g.letter) {
			closing := quoted && i > lastLetter(in)
			if len(out) > 0 && foreign[out[len(out)-1].letter] != "" && !closing {
				prev := &out[len(out)-1]
				prev.sound = foreign[prev.letter]
				continue
			}
			quoted = true
		}
		out = append(out, g)
	}
	return out
}

func isGeresh(c rune) bool { return c == geresh || strings.ContainsRune("'‘’", c) }

// readKol reads the word kol (all) with o, also behind prefixes. Niqqud writes it
// with the mark that means a in almost every other word.
func readKol(word []glyph) []glyph {
	end := lastLetter(word)
	if end < 1 || word[end].letter != 'ל' || hasVowel(word[end]) || word[end-1].letter != 'כ' || !word[end-1].has(qamats) {
		return word
	}
	for _, g := range word[:end-1] {
		if isLetter(g.letter) && !strings.ContainsRune("ובהכלמש", g.letter) {
			return word
		}
	}
	word[end-1].marks += string(qamatsQatan)
	return word
}

// splitFurtivePatah moves an a under a final guttural in front of it: ruach, not
// rucha. The stress is then on the syllable before.
func splitFurtivePatah(word []glyph) ([]glyph, bool) {
	end := lastLetter(word)
	if end < 1 || !word[end].has(patah) {
		return word, false
	}
	g := word[end]
	g.marks = strings.ReplaceAll(g.marks, string(patah), "")
	if hasVowel(g) {
		return word, false
	}
	if g.letter != 'ח' && g.letter != 'ע' && (g.letter != 'ה' || !g.has(dagesh)) {
		return word, false
	}
	carrier := glyph{letter: 'א', marks: string(patah)}
	return slices.Concat(word[:end], []glyph{carrier, g}, word[end+1:]), true
}

// lastLetter returns the position of the last Hebrew letter, or -1.
func lastLetter(word []glyph) int {
	for i := len(word) - 1; i >= 0; i-- {
		if isLetter(word[i].letter) {
			return i
		}
	}
	return -1
}

// consonant returns the sound of the letter itself, "" when it is silent.
func consonant(g glyph, final bool) string {
	if g.sound != "" {
		return g.sound
	}
	switch g.letter {
	case 'ה':
		if final && !g.has(dagesh) {
			return ""
		}
		return "h"
	case 'ש':
		if g.has(sinDot) && !g.has('\u05C1') {
			return "s"
		}
		return "ʃ"
	case 'ב':
		return hardOrSoft(g, "b", "v")
	case 'כ', 'ך':
		return hardOrSoft(g, "k", "χ")
	case 'פ', 'ף':
		return hardOrSoft(g, "p", "f")
	}
	return plainConsonants[g.letter]
}

var plainConsonants = map[rune]string{
	'ג': "g", 'ד': "d", 'ו': "v", 'ז': "z", 'ח': "χ", 'ט': "t", 'י': "j", 'ל': "l", 'מ': "m", 'ם': "m",
	'נ': "n", 'ן': "n", 'ס': "s", 'צ': "ts", 'ץ': "ts", 'ק': "k", 'ר': "ʁ", 'ת': "t",
}

func hardOrSoft(g glyph, hard, soft string) string {
	if g.has(dagesh) {
		return hard
	}
	return soft
}

// vowelSounds is in the order in which marks win when a letter has several.
var vowelSounds = []struct {
	mark rune
	ipa  string
}{
	{qamatsQatan, "o"}, {qubuts, "u"}, {hiriq, "i"}, {tsere, "e"}, {segol, "e"}, {patah, "a"}, {qamats, "a"},
	{hatafPatah, "a"}, {hatafSegol, "e"}, {hatafQamats, "o"}, {sheva, schwa}, {holam, "o"}, {holamHaser, "o"},
}

func vowel(g glyph) string {
	for _, v := range vowelSounds {
		if g.has(v.mark) {
			return v.ipa
		}
	}
	return ""
}

func hasVowel(g glyph) bool { return vowel(g) != "" }

// isHolamMale: the vav is only the carrier of the vowel o.
func isHolamMale(g glyph) bool { return g.letter == 'ו' && g.has(holam) && !g.has(dagesh) }

// isShuruk: a vav with a dagesh and no vowel is the vowel u.
func isShuruk(g glyph) bool { return g.letter == 'ו' && g.has(dagesh) && !hasVowel(g) }

func segments(in []glyph) []segment {
	var segs []segment
	onset := ""
	add := func(nucleus string, dagesh bool) {
		segs = append(segs, segment{onset: onset, nucleus: nucleus, dagesh: dagesh})
		onset = ""
	}
	for i := 0; i < len(in); i++ {
		g := in[i]
		last := i == len(in)-1
		switch {
		case isShuruk(g):
			add("u", false)
		case isHolamMale(g):
			add("o", false)
		case g.has(hiriq) && !last && in[i+1].letter == 'י' && !hasVowel(in[i+1]):
			onset += consonant(g, false)
			add("i", false)
			i++ // the yod only lengthens the vowel
		case hasVowel(g):
			onset += consonant(g, last)
			add(vowel(g), g.has(dagesh))
		case g.letter == 'א' || g.letter == 'ע':
			onset += glottal
		default:
			onset += consonant(g, last)
		}
	}
	if len(segs) > 0 {
		segs[len(segs)-1].coda = onset
	}
	return segs
}

// resolveSheva reads a sheva as e at the start of a word, under a doubled
// consonant and after another sheva. Elsewhere it is silent, and its consonants
// close the syllable before it.
func resolveSheva(segs []segment) []segment {
	var out []segment
	afterSilent := false
	for i, s := range segs {
		silent := s.nucleus == schwa && i > 0 && !s.dagesh && !afterSilent
		afterSilent = silent
		if silent {
			out[len(out)-1].coda += s.onset + s.coda
			continue
		}
		if s.nucleus == schwa {
			s.nucleus = "e"
		}
		out = append(out, s)
	}
	return out
}

// addStress marks the last syllable, but the one before it when the word ends in a
// furtive patah or has two syllables and ends in a consonant.
func addStress(segs []segment, furtive bool) string {
	stressed := len(segs) - 1
	if len(segs) > 1 && furtive || len(segs) == 2 && segs[1].coda != "" {
		stressed--
	}
	var b strings.Builder
	for i, s := range segs {
		if i == stressed {
			s.nucleus = stress + s.nucleus
		}
		b.WriteString(s.String())
	}
	return b.String()
}

// dropGlottals keeps a glottal stop only in front of a vowel.
func dropGlottals(ipa string) string {
	parts := strings.Split(ipa, glottal)
	var b strings.Builder
	b.WriteString(parts[0])
	for _, p := range parts[1:] {
		if p != "" && strings.ContainsAny(string([]rune(p)[0]), vowels+stress) {
			b.WriteString(glottal)
		}
		b.WriteString(p)
	}
	return b.String()
}
