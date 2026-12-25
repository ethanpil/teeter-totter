package misaki

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// stress says how to change the stress of a dictionary entry.
type stress int

const (
	asListed  stress = iota
	lower            // the main stress becomes a side stress
	spelled          // lower, and add a side stress if there is none
	atLeast          // add a side stress if there is none
	strongest        // the main stress is needed
)

func applyStress(sounds string, s stress) string {
	hasPrimary, hasSecondary := strings.Contains(sounds, primary), strings.Contains(sounds, secondary)
	none := !hasPrimary && !hasSecondary
	switch {
	case (s == lower || s == spelled) && hasPrimary:
		return strings.ReplaceAll(strings.ReplaceAll(sounds, secondary, ""), primary, secondary)
	case (s == spelled || s == atLeast) && none:
		return addStress(sounds, secondary)
	case s == strongest && none:
		return addStress(sounds, primary)
	case s == strongest && !hasPrimary:
		return strings.ReplaceAll(sounds, secondary, primary)
	}
	return sounds
}

// addStress puts mark before the first vowel.
func addStress(sounds, mark string) string {
	if i := strings.IndexAny(sounds, vowels); i >= 0 {
		return sounds[:i] + mark + sounds[i:]
	}
	return sounds
}

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

// Word lists that stand in for a part-of-speech tagger. They are only asked
// about words that are said in more than one way.
var (
	beforeVerbs = set(`to will would can could shall should may might must do does did don't doesn't didn't won't
		can't couldn't wouldn't shouldn't cannot not never i you we they who let's please and'll i'll you'll we'll
		they'll he'll she'll it'll i'd you'd we'd they'd he'd she'd also always`)
	beforeNouns = set(`the a an this that these those my your his her its our their some any no each every of in on
		for with by at from as into about between new old good great big small first second last next more most very
		same own other`)
	beforeParticiples = set(`have has had having i've you've we've they've he's she's it's is was were are been being
		be get got well just already`)
	beforeThat = set(`of in at by for with from to on like and but or all is was do did than after before about upon
		through ,`)
	singular  = set(`he she it who that which`)
	people    = set(`he she they we i it who`)
	pronouns  = set(`i you we they`)
	objects   = set(`the a an my your his her its our their this that these those it them me us`)
	pastWords = set(`yesterday ago last had was were did said`)
	toBe      = set(`is are was were be been`)
)

// letterWords are said letter by letter when they are in capitals, although the
// dictionaries have an ordinary word with the same letters.
var letterWords = set(`US AM IT ID AD LA PA MA BA ER ETA EST ALS LED IDS`)

// spelledOut tells "the IT department" and "9 AM" from "DO IT NOW" and "I AM".
func spelledOut(w string, a around) bool {
	return letterWords[w] && !a.shouted && !(w == "AM" && (a.before == "i" || a.after == "i"))
}

// chooseRole guesses the part of speech of a word that has several entries.
// word is in small letters, sounds is its dictionary column.
func chooseRole(word, sounds string, a around) string {
	const (
		normal = "DEFAULT"
		noun   = "NOUN"
		verb   = "VERB"
	)
	before := a.before
	switch word {
	case "that", "that's":
		if before == "" || beforeThat[before] || a.next == silence {
			return "DT"
		}
		return normal
	case "read", "reread", "wound":
		switch {
		case word == "wound" && people[before]:
			return "VBD"
		case beforeParticiples[before]:
			return "VBN"
		case a.past && (pronouns[before] || !beforeVerbs[before]):
			return "VBD"
		}
		return normal
	case "live", "lives", "lived":
		if beforeNouns[before] && word != "lived" {
			return noun
		}
		return verb
	}
	switch {
	case (before == "" || before == ",") && objects[a.after]: // "Close the door"
		return verb
	case beforeVerbs[before], strings.HasSuffix(word, "s") && singular[before]:
		return verb
	case !beforeNouns[before]:
		return normal
	case strings.Contains(sounds, noun+"="):
		return noun
	case strings.Contains(sounds, "ADJ=") && strings.HasSuffix(word, "ate"):
		return "ADJ"
	}
	return normal
}

// pick returns the way of saying word that fits its surroundings.
func pick(word, sounds string, a around) string {
	if a.next == silence {
		if last, ok := role(sounds, "None"); ok {
			return last
		}
	}
	if s, ok := role(sounds, chooseRole(word, sounds, a)); ok && s != "" {
		return s
	}
	s, _ := role(sounds, "DEFAULT")
	return s
}

// word says one word from the dictionaries; ok is false when it is unknown.
func (e *english) word(w string, a around) (sounds string, ok bool) {
	w = norm.NFKC.String(strings.NewReplacer("‘", "'", "’", "'").Replace(w))
	small := strings.ToLower(w)
	if sounds := e.littleWord(w, small, a); sounds != "" {
		return sounds, true
	}
	if isAbbreviation(w) {
		return e.spell(w)
	}
	s := asListed
	switch w {
	case small:
	case strings.ToUpper(w):
		s = strongest
	default:
		s = atLeast
	}
	if e.betterSmall(w, small, s, a) {
		w = small
	}
	switch {
	case e.known(w):
		return e.lookup(w, small, s, a)
	case strings.HasSuffix(w, "s'") && e.known(strings.TrimSuffix(w, "s'")+"'s"): // "dogs'" is said like "dog's"
		return e.lookup(strings.TrimSuffix(w, "s'")+"'s", small, s, a)
	case strings.HasSuffix(w, "'") && e.known(w[:len(w)-1]):
		return e.lookup(w[:len(w)-1], small, s, a)
	}
	return e.inflect(w, small, s, a)
}

// littleWord says the words whose sound depends on what follows, or returns "".
func (e *english) littleWord(w, small string, a around) string {
	switch {
	case w == "A" && !(a.next != silence && a.afterIsSmall): // the letter
		return "ˈA"
	case small == "a" && a.next == silence:
		return "ˈA"
	case small == "a":
		return "ɐ"
	case small == "an":
		return "ɐn"
	case w == "am" && a.next != silence:
		return "ɐm"
	case w == "I":
		return "ˌI"
	case w == "to" || w == "To":
		switch a.next {
		case consonant:
			return "tə"
		case vowel:
			return "tʊ"
		}
		return e.words.column("to", gold)
	case w == "in" || w == "In":
		if a.next == silence {
			return "ˈɪn"
		}
		return "ɪn"
	case small == "the":
		if a.next == vowel {
			return "ði"
		}
		return "ðə"
	case small == "used":
		name := "DEFAULT"
		if a.after == "to" && !toBe[a.before] { // "I used to", not "I am used to"
			name = "VBD"
		}
		sounds, _ := role(e.words.column("used", gold), name)
		return sounds
	}
	return ""
}

// isAbbreviation reports "U.S." and "a.m": letters with dots between them.
func isAbbreviation(w string) bool {
	if !strings.Contains(strings.Trim(w, "."), ".") || !isLetters(strings.ReplaceAll(w, ".", "")) {
		return false
	}
	for part := range strings.SplitSeq(w, ".") {
		if utf8.RuneCountInString(part) > 2 {
			return false
		}
	}
	return true
}

// betterSmall reports whether "HELLO" or "Hello" should be looked up as "hello".
func (e *english) betterSmall(w, small string, s stress, a around) bool {
	_, n := utf8.DecodeRuneInString(w)
	rest := w[n:]
	if rest == "" || w == small || !isLetters(strings.ReplaceAll(w, "'", "")) || e.listed(w) || spelledOut(w, a) {
		return false
	}
	if w != strings.ToUpper(w) && rest != strings.ToLower(rest) {
		return false
	}
	if e.listed(small) {
		return true
	}
	_, ok := e.inflect(small, small, s, a)
	return ok && utf8.RuneCountInString(w) > 4
}

// listed reports a dictionary entry under this spelling.
func (e *english) listed(w string) bool {
	return e.words.find(w, gold) != "" || e.words.find(w, silver) != ""
}

// known reports whether lookup can say w, spelling it out if need be.
func (e *english) known(w string) bool {
	if e.listed(w) {
		return true
	}
	if !isASCIILetters(w) {
		return false
	}
	return w[1:] == strings.ToUpper(w[1:]) || w == strings.ToUpper(w) && e.words.find(strings.ToLower(w), gold) != ""
}

func isASCIILetters(s string) bool {
	for _, r := range s {
		if r >= utf8.RuneSelf || !unicode.IsLetter(r) {
			return false
		}
	}
	return s != ""
}

// lookup says a known word. small is the word as it was written, in small
// letters, before any ending was taken off.
func (e *english) lookup(w, small string, s stress, a around) (string, bool) {
	if spelledOut(w, a) {
		return e.spell(w)
	}
	capitals := w == strings.ToUpper(w) && e.words.find(w, gold) == ""
	if capitals {
		w = strings.ToLower(w)
	}
	sounds := e.words.find(w, gold)
	if sounds == "" && !capitals {
		sounds = e.words.find(w, silver)
	}
	if strings.Contains(sounds, "=") {
		sounds = pick(small, sounds, a)
	}
	if sounds == "" || capitals && !strings.Contains(sounds, primary) {
		if letters, ok := e.spell(w); ok {
			return letters, true
		}
	}
	return applyStress(sounds, s), sounds != ""
}

// spell says the letters of w one by one, with the stress on the last.
func (e *english) spell(w string) (string, bool) {
	var b strings.Builder
	for _, c := range w {
		if !unicode.IsLetter(c) {
			continue
		}
		letter := e.words.find(string(unicode.ToUpper(c)), gold)
		if letter == "" {
			return "", false
		}
		b.WriteString(letter)
	}
	sounds := applyStress(b.String(), spelled)
	if i := strings.LastIndex(sounds, secondary); i >= 0 {
		sounds = sounds[:i] + primary + sounds[i+len(secondary):]
	}
	return sounds, sounds != ""
}

// inflect says a word by its stem and an ending: "watches", "Paul's", "loving".
func (e *english) inflect(w, small string, s stress, a around) (string, bool) {
	stem, ending := "", (func(string) string)(nil)
	switch {
	case len(w) >= 3 && strings.HasSuffix(w, "s"):
		stem, ending = e.stemOfS(w), e.addS
	case len(w) >= 4 && strings.HasSuffix(w, "d"):
		stem, ending = e.stemOfED(w), e.addED
	case len(w) >= 5 && strings.HasSuffix(w, "ing"):
		stem, ending = e.stemOfING(w), e.addING
		if s == asListed {
			s = atLeast
		}
	}
	if stem == "" {
		return "", false
	}
	sounds, ok := e.lookup(stem, small, s, a)
	if !ok {
		return "", false
	}
	sounds = ending(sounds)
	return sounds, sounds != ""
}

func (e *english) stemOfS(w string) string {
	n := len(w)
	switch {
	case !strings.HasSuffix(w, "ss") && e.known(w[:n-1]):
		return w[:n-1]
	case (strings.HasSuffix(w, "'s") || n > 4 && strings.HasSuffix(w, "es") && !strings.HasSuffix(w, "ies")) && e.known(w[:n-2]):
		return w[:n-2]
	case n > 4 && strings.HasSuffix(w, "ies") && e.known(w[:n-3]+"y"):
		return w[:n-3] + "y"
	}
	return ""
}

func (e *english) stemOfED(w string) string {
	n := len(w)
	switch {
	case !strings.HasSuffix(w, "dd") && e.known(w[:n-1]):
		return w[:n-1]
	case n > 4 && strings.HasSuffix(w, "ed") && !strings.HasSuffix(w, "eed") && e.known(w[:n-2]):
		return w[:n-2]
	}
	return ""
}

func (e *english) stemOfING(w string) string {
	n := len(w)
	doubled := n > 5 && (w[n-4] == w[n-5] && strings.Contains("bcdgklmnprstvxz", w[n-4:n-3]) || strings.HasSuffix(w, "cking"))
	switch {
	case n > 5 && e.known(w[:n-3]):
		return w[:n-3]
	case e.known(w[:n-3] + "e"):
		return w[:n-3] + "e"
	case doubled && e.known(w[:n-4]):
		return w[:n-4]
	}
	return ""
}

// flapped are the sounds after which an American t turns soft, as in "waited".
const flapped = "AIOWYiuæɑəɛɪɹʊʌ"

func (e *english) addS(stem string) string {
	last, _ := utf8.DecodeLastRuneInString(stem)
	switch {
	case strings.ContainsRune("ptkfθ", last):
		return stem + "s"
	case !strings.ContainsRune("szʃʒʧʤ", last):
		return stem + "z"
	case e.british:
		return stem + "ɪz"
	}
	return stem + "ᵻz"
}

func (e *english) addED(stem string) string {
	last, n := utf8.DecodeLastRuneInString(stem)
	switch {
	case strings.ContainsRune("pkfθʃsʧ", last):
		return stem + "t"
	case last == 'd' && e.british:
		return stem + "ɪd"
	case last == 'd':
		return stem + "ᵻd"
	case last != 't':
		return stem + "d"
	case e.british || len(stem) == n:
		return stem + "ɪd"
	case endsFlapped(stem):
		return stem[:len(stem)-n] + "ɾᵻd"
	}
	return stem + "ᵻd"
}

// addING returns "" when the ending cannot simply be added.
func (e *english) addING(stem string) string {
	switch {
	case e.british && (strings.HasSuffix(stem, "ə") || strings.HasSuffix(stem, "ː")):
		return ""
	case !e.british && strings.HasSuffix(stem, "t") && endsFlapped(stem):
		return strings.TrimSuffix(stem, "t") + "ɾɪŋ"
	}
	return stem + "ɪŋ"
}

// endsFlapped looks at the sound before the last one.
func endsFlapped(stem string) bool {
	_, n := utf8.DecodeLastRuneInString(stem)
	before, _ := utf8.DecodeLastRuneInString(stem[:len(stem)-n])
	return strings.ContainsRune(flapped, before)
}
