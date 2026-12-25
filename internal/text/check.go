package text

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// Kinds and severities of core.Issue.
const (
	kindTag           = "tag"
	kindCharacter     = "character"
	kindLanguage      = "language"
	kindPronunciation = "pronunciation"
	kindAwkward       = "awkward"
	kindLength        = "length"

	info    = "info"
	warning = "warning"
	failure = "error"
)

// maxMore limits how many places one issue lists. Count still says them all.
const maxMore = 500

// Check looks for things in the text that may sound wrong. It is quick enough
// to run on every key press. An issue about the whole text has Start and End 0.
func Check(src string, o Options) []core.Issue {
	_, issues := Review(src, o)
	return issues
}

// Review is Plan and Check in one go, for callers that need both.
func Review(src string, o Options) ([]Section, []core.Issue) {
	p := newPlanner(src, o)
	sections := p.sections()
	c := checker{planner: p, byKey: map[string]int{}, model: "This model"}
	if o.Spec != nil && o.Spec.Name != "" {
		c.model = o.Spec.Name
	}
	if strings.TrimSpace(p.src) != "" {
		c.run(sections)
	}
	return sections, c.sorted()
}

type checker struct {
	*planner
	issues []core.Issue
	byKey  map[string]int // merge key -> index in issues
	model  string
	// bracketed holds the places that unknownTag reported, in order.
	bracketed []extent
}

func (c *checker) run(sections []Section) {
	for _, it := range c.items {
		switch it.Kind {
		case KindTag:
			c.tag(it)
		case KindPause:
			c.pause(it)
		case KindPhonetic:
			c.phonetic(it)
		case KindText:
			c.brackets(it)
			c.stageDirections(it)
		}
	}
	c.characters()
	wrong, sameLetters := c.language()
	if wrong == "" || sameLetters { // else nearly every letter would be listed
		c.unreadable(sections)
	}
	c.words(c.lang.english() && wrong == "")
	c.lengths(sections)
}

// add records an issue at src[from:to]. Issues with the same key become one.
func (c *checker) add(key string, from, to int, is core.Issue) {
	is.Start, is.End, is.Count = c.pos.at(from), c.pos.at(to), 1
	i, seen := c.byKey[key]
	if !seen {
		c.byKey[key] = len(c.issues)
		c.issues = append(c.issues, is)
		return
	}
	first := &c.issues[i]
	first.Count++
	if len(first.More) < maxMore {
		first.More = append(first.More, core.Edit{Start: is.Start, End: is.End, Replace: is.Replace})
	}
}

// sorted puts the most serious issues first, then goes by place in the text.
func (c *checker) sorted() []core.Issue {
	rank := map[string]int{failure: 0, warning: 1, info: 2}
	slices.SortStableFunc(c.issues, func(a, b core.Issue) int {
		return cmp.Or(cmp.Compare(rank[a.Severity], rank[b.Severity]), cmp.Compare(a.Start, b.Start))
	})
	return c.issues
}

// ---- tags and brackets -----------------------------------------------------

func (c *checker) tag(it Item) {
	tag, exact := modelTag(c.o.Spec, it.Tag)
	switch {
	case exact:
	case c.o.KeepTags:
		c.add("tag:"+it.Tag, it.from, it.to, core.Issue{Kind: kindTag, Severity: warning, OfModel: true,
			Message: fmt.Sprintf("%s has no “%s” sound, so it may read the tag aloud.", c.model, it.Tag), Fix: "Remove it"})
	case tag != nil:
		c.add("tag:"+it.Tag, it.from, it.to, core.Issue{Kind: kindTag, Severity: info, OfModel: true,
			Message: fmt.Sprintf("%s has no “%s” sound, so it uses “%s” instead.", c.model, it.Tag, tagKey(tag.ID))})
	default:
		c.add("tag:"+it.Tag, it.from, it.to, core.Issue{Kind: kindTag, Severity: warning, OfModel: true,
			Message: fmt.Sprintf("%s has no “%s” sound, so it is left out.", c.model, it.Tag), Fix: "Remove it"})
	}
}

func (c *checker) pause(it Item) {
	secs := ClampPause(it.Seconds)
	if secs == it.Seconds {
		return
	}
	fixed := "[pause " + strconv.FormatFloat(secs, 'f', -1, 64) + "s]"
	c.add("pause:"+fixed, it.from, it.to, core.Issue{Kind: kindTag, Severity: warning,
		Message: "A pause can last from 0.05 to 60 seconds, so this one becomes " + fixed + ".",
		Fix:     "Change to " + fixed, Replace: fixed})
}

func (c *checker) phonetic(it Item) {
	if c.phonemes {
		return
	}
	c.add("phonetic", it.from, it.to, core.Issue{Kind: kindPronunciation, Severity: info, OfModel: true,
		Message: c.model + " does not use phonetic spelling, so the plain word is read.",
		Fix:     "Use the plain word", Replace: it.Word})
}

// brackets looks at bracketed words that Parse did not take for markup.
func (c *checker) brackets(it Item) {
	for i := it.from; i < it.to; {
		n := strings.IndexAny(c.src[i:it.to], "[]<")
		if n < 0 {
			return
		}
		i += n
		switch c.src[i] {
		case '[':
			i += c.openBracket(i, it.to)
		case ']':
			c.strayBracket(it.from, i)
			i++
		default:
			i += c.angleBracket(i, it.to)
		}
	}
}

func (c *checker) openBracket(i, end int) int {
	inner, n := bracketed(c.src[i:end])
	if n == 0 {
		c.unclosed(i, end, "[")
		return 1
	}
	link := i+n < end && c.src[i+n] == '(' && linkTarget(c.src[i+n:end]) > 0
	if name := strings.TrimSpace(inner); name != "" && name != "x" && name != "X" && !link {
		c.unknownTag(name, i, i+n)
	}
	return n
}

func (c *checker) unknownTag(name string, from, to int) {
	written := c.src[from:to]
	c.bracketed = append(c.bracketed, extent{from, to})
	if strings.Trim(name, "0123456789,-– ") == "" {
		c.add("reference", from, to, core.Issue{Kind: kindTag, Severity: info,
			Message: "Numbers in brackets, such as " + written + ", are read aloud.", Fix: "Remove them"})
		return
	}
	if strings.HasPrefix(strings.ToLower(name), "pause") {
		c.add("pause", from, to, core.Issue{Kind: kindTag, Severity: warning,
			Message: "Write a pause like this: [pause 1s] or [pause 500ms].", Fix: "Change to [pause 1s]", Replace: "[pause 1s]"})
		return
	}
	if meant := c.suggestTag(name); meant != "" {
		mark := tagMark(meant)
		c.add("tag?"+written, from, to, core.Issue{Kind: kindTag, Severity: warning,
			Message: fmt.Sprintf("“%s” is not a tag. Did you mean %s?", written, mark),
			Fix:     "Change to " + mark, Replace: mark})
		return
	}
	c.add("tag?"+written, from, to, core.Issue{Kind: kindTag, Severity: warning,
		Message: fmt.Sprintf("“%s” is not a tag, so it is read aloud.", clip(written, 40)), Fix: "Remove it"})
}

// suggestTag prefers the tags this model can make.
func (c *checker) suggestTag(name string) string {
	if c.o.Spec != nil {
		var own []string
		for _, t := range c.o.Spec.Tags {
			own = append(own, t.ID)
		}
		if meant := closestTag(name, own); meant != "" {
			return meant
		}
	}
	return closestTag(name, commonTags)
}

func (c *checker) unclosed(i, end int, bracket string) {
	is := core.Issue{Kind: kindTag, Severity: warning, Message: "This bracket is never closed.", Fix: "Remove the bracket"}
	if to, id := c.tagAfter(i+1, end); id != "" {
		is.Message = fmt.Sprintf("The tag “%s” has no closing bracket.", bracket+tagKey(id))
		is.Fix, is.Replace = "Change to "+tagMark(id), tagMark(id)
		c.add("open:"+id, i, to, is)
		return
	}
	if bracket == "[" {
		c.add("open", i, i+1, is)
	}
}

// tagAfter finds a known tag of one or two words that starts at i.
func (c *checker) tagAfter(i, end int) (to int, id string) {
	one := wordEnd(c.src[:end], i)
	if one < end && c.src[one] == ' ' {
		two := wordEnd(c.src[:end], one+1)
		if id, ok := c.tags.find(c.src[i:two]); ok && two > one+1 {
			return two, id
		}
	}
	if id, ok := c.tags.find(c.src[i:one]); ok {
		return one, id
	}
	return i, ""
}

func (c *checker) strayBracket(lineFrom, i int) {
	from := i - len(wordBefore(c.src, i))
	if id, ok := c.tags.find(c.src[from:i]); ok && from >= lineFrom {
		c.add("close:"+id, from, i+1, core.Issue{Kind: kindTag, Severity: warning,
			Message: fmt.Sprintf("The tag “%s]” has no opening bracket.", tagKey(id)),
			Fix:     "Change to " + tagMark(id), Replace: tagMark(id)})
		return
	}
	c.add("close", i, i+1, core.Issue{Kind: kindTag, Severity: warning,
		Message: "This bracket was never opened.", Fix: "Remove the bracket"})
}

func (c *checker) angleBracket(i, end int) int {
	s := c.src[i:end]
	if len(s) < 2 || !isASCIILetter(s[1]) && s[1] != '/' && s[1] != '!' {
		return 1
	}
	if n := htmlTag(s); n > 0 {
		if !c.o.Tidy {
			c.add("html", i, i+n, core.Issue{Kind: kindAwkward, Severity: warning,
				Message: "This is code from a web page and may be read aloud.", Fix: "Remove it"})
		}
		return n
	}
	inner, n := bracketed(s)
	if n == 0 {
		c.unclosed(i, end, "<")
		return 1
	}
	if name := strings.TrimSpace(inner); wordEnd(name, 0) == len(name) && c.suggestTag(name) != "" {
		c.unknownTag(name, i, i+n)
	}
	return n
}

// stageDirections finds "(laughs)" and "*sighs*", which are common in scripts
// but are only words to a model.
func (c *checker) stageDirections(it Item) {
	if !strings.ContainsAny(it.Source, "(*") {
		return
	}
	for i := it.from; i < it.to; i++ {
		closing := byte(')')
		switch c.src[i] {
		case '(':
		case '*':
			closing = '*'
		default:
			continue
		}
		n := strings.IndexByte(c.src[i+1:min(it.to, i+30)], closing)
		if n <= 0 {
			continue
		}
		to := i + n + 2
		id, ok := c.tags.find(c.src[i+1 : to-1])
		if !ok {
			continue
		}
		is := core.Issue{Kind: kindTag, Severity: info, Fix: "Remove it",
			Message: fmt.Sprintf("“%s” is read as a word.", c.src[i:to])}
		if tag, _ := modelTag(c.o.Spec, id); tag != nil {
			mark := tagMark(tag.ID)
			is.Message += " For the sound, write " + mark + "."
			is.Fix, is.Replace = "Change to "+mark, mark
		}
		c.add("stage:"+id, i, to, is)
		i = to - 1
	}
}

// ---- characters ------------------------------------------------------------

func (c *checker) characters() {
	if isPlainASCII(c.src) {
		return
	}
	hidden := core.Issue{Kind: kindCharacter, Severity: info, Fix: "Remove them",
		Message: "Hidden characters, usually from pasted text, are ignored."}
	emoji := core.Issue{Kind: kindCharacter, Severity: info, Fix: "Remove them", Message: "Emoji are left out."}
	if !c.o.Tidy {
		hidden.Severity, hidden.Message = warning, "Hidden characters, usually from pasted text, can confuse the voice."
		emoji.Severity, emoji.Message = warning, "Emoji may be skipped or read out as words."
	}
	before := rune(0)
	for i := 0; i < len(c.src); {
		r, n := utf8.DecodeRuneInString(c.src[i:])
		switch {
		case r < utf8.RuneSelf && !isHidden(r):
		case isEmoji(r):
			n = emojiLength(c.src[i:])
			c.add("emoji", i, i+n, emoji)
		case r == replacementChar:
			c.add("lost", i, i+n, core.Issue{Kind: kindCharacter, Severity: warning, Fix: "Remove them",
				Message: "Some letters were lost before the text got here and show as “\uFFFD”."})
		case isHidden(r) && !isJoinerInWord(r, before) && !isDirectionMark(r):
			c.add("hidden", i, i+n, hidden)
		}
		before = r
		i += n
	}
}

// isDirectionMark reports marks that right-to-left text uses on purpose.
func isDirectionMark(r rune) bool { return r == '\u200E' || r == '\u200F' || r == '\u061C' }

// emojiLength measures an emoji with its skin tone, joined parts and so on.
func emojiLength(s string) int {
	for i, r := range s {
		if !isEmoji(r) && !isEmojiPart(r) {
			return i
		}
	}
	return len(s)
}

const maxUnreadable = 8

// unreadable asks the engine which characters it has no sound for.
func (c *checker) unreadable(sections []Section) {
	if c.o.Spec == nil {
		return
	}
	engine, ok := core.EngineByName(c.o.Spec.Engine)
	if !ok || engine.Unsupported == nil {
		return
	}
	bad := map[rune]bool{}
	for _, r := range engine.Unsupported(c.o.Spec, c.o.Language, distinctRunes(sections)) {
		if !unicode.IsSpace(r) {
			bad[r] = true
		}
	}
	if len(bad) == 0 {
		return
	}
	for i, r := range c.src {
		if !bad[r] || isEmoji(r) || isHidden(r) {
			continue
		}
		is := core.Issue{Kind: kindCharacter, Severity: warning, OfModel: true, Fix: "Remove it",
			Message: fmt.Sprintf("%s cannot read “%c” and will probably skip it.", c.model, r)}
		key := "char:" + string(r)
		if len(bad) > maxUnreadable {
			key, is.Fix = "chars", "Remove them"
			is.Message = c.model + " cannot read some of these characters and will probably skip them."
		}
		c.add(key, i, i+utf8.RuneLen(r), is)
	}
}

func distinctRunes(sections []Section) string {
	seen := map[rune]bool{}
	var b strings.Builder
	for _, s := range sections {
		for _, span := range s.Spans {
			for _, r := range span.Text + span.Word {
				if r >= utf8.RuneSelf || !isASCIILetter(byte(r)) && r != ' ' {
					if !seen[r] {
						seen[r] = true
						b.WriteRune(r)
					}
				}
			}
		}
	}
	return b.String()
}

// ---- language --------------------------------------------------------------

// language reports text in another language than the voice speaks. sameLetters
// is true when both are written with the same kind of letters.
func (c *checker) language() (wrong string, sameLetters bool) {
	if c.lang.base == "" {
		return "", true
	}
	wrong, sameLetters = c.lang.wrongLanguage(c.sample())
	if wrong == "" {
		return "", true
	}
	name := cmp.Or(detectable[c.lang.base].name, c.o.Language)
	if c.o.Spec != nil {
		if l := c.o.Spec.Language(c.o.Language); l != nil && l.Name != "" {
			name = l.Name
		}
	}
	is := core.Issue{Kind: kindLanguage, Severity: warning, OfModel: true,
		Message: fmt.Sprintf("The text looks like %s, but the voice speaks %s.", wrong, name)}
	c.add("language", 0, 0, is)
	return wrong, sameLetters
}

// sample returns the start of the text without markup and addresses.
func (c *checker) sample() string {
	var b strings.Builder
	for _, it := range c.items {
		if it.Kind != KindText {
			continue
		}
		for _, w := range strings.Fields(cleanHidden(firstBytes(it.Source, 8*letterSample))) {
			if _, possible := addressEnd(w); possible && addressKindOf(strings.TrimRight(w, ".,;:!?)")) != notAddress {
				continue
			}
			b.WriteString(w)
			b.WriteByte(' ')
			if b.Len() > 2*letterSample {
				return b.String()
			}
		}
	}
	return b.String()
}

// ---- length ----------------------------------------------------------------

const (
	shortText       = 10 // characters
	shortWideText   = 4
	unpunctuated    = 45 // words
	unpunctuatedCJK = 80 // characters
)

func (c *checker) lengths(sections []Section) {
	if len(sections) == 0 {
		c.add("nothing", 0, 0, core.Issue{Kind: kindLength, Severity: failure,
			Message: "There is nothing to read aloud here."})
		return
	}
	limit := shortText
	if isUnspaced(lastWordRune(sections[0].Text())) {
		limit = shortWideText
	}
	if len(sections) == 1 && sections[0].Characters < limit {
		c.add("short", 0, 0, core.Issue{Kind: kindLength, Severity: info,
			Message: "Very short text can sound odd. A whole sentence works better."})
	}
	for _, l := range c.long {
		if c.noPunctuation(l.extent) || !l.split {
			continue
		}
		c.add("long", l.from, l.to, core.Issue{Kind: kindLength, Severity: warning,
			Message: fmt.Sprintf("This sentence is too long for %s in one go, so it is split. Shorter sentences sound better.", c.model)})
	}
}

func lastWordRune(s string) rune {
	return lastRune(strings.TrimRightFunc(s, func(r rune) bool { return !isWordRune(r) }))
}

// noPunctuation reports sentences that go on without any mark to breathe at.
func (c *checker) noPunctuation(e extent) bool {
	s := c.shade[e.from:e.to]
	if strings.IndexFunc(s[:len(s)-1], func(r rune) bool { return isPause(r) || endsSentence(r) }) >= 0 {
		return false
	}
	words := len(strings.Fields(s))
	wide := isUnspaced(lastWordRune(s)) && utf8.RuneCountInString(s) >= unpunctuatedCJK
	if words < unpunctuated && !wide {
		return false
	}
	c.add("unpunctuated", e.from, e.to, core.Issue{Kind: kindAwkward, Severity: warning,
		Message: "This part has no punctuation, so the voice does not know where to pause."})
	return true
}

func clip(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:limit])) + "…"
}
