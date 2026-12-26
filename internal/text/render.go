package text

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/text/numbers"
)

// spanBuilder collects spans and keeps the spacing between them right: single
// spaces, none at the ends, none before punctuation.
type spanBuilder struct {
	exact bool // copy text as it is, spacing included
	spans []core.Span
	text  strings.Builder
	last  rune // last visible character, 0 at the start; tags count as a letter
	space bool // white space is due before the next word
	line  bool // that white space contains a line break
}

func (b *spanBuilder) add(s string) {
	if b.exact {
		if b.space && (b.last == 0 || unicode.IsSpace(b.last)) { // a tag was left out here
			s = strings.TrimPrefix(s, " ")
		}
		if s != "" {
			b.text.WriteString(s)
			b.last, b.space = lastRune(s), false
		}
		return
	}
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if unicode.IsSpace(r) {
			b.space = true
			b.line = b.line || r == '\n'
			i += n
			continue
		}
		if b.space {
			b.flushSpace(r, s[i:])
		}
		b.text.WriteString(s[i : i+n])
		b.last = r
		i += n
	}
}

func (b *spanBuilder) flushSpace(next rune, rest string) {
	unwanted := b.last == 0 || hugsLeft(rest) || b.line && isWide(b.last) && isWide(next)
	if !unwanted {
		b.text.WriteByte(' ')
	}
	b.space, b.line = false, false
}

// hugsLeft reports whether s starts with punctuation that belongs to the word
// before it, as opposed to ".5" or "...and".
func hugsLeft(s string) bool {
	rest := strings.TrimLeft(s, ".,;:!?)…")
	return len(rest) < len(s) && !isWordRune(firstRune(rest))
}

func (b *spanBuilder) special(s core.Span) {
	if b.space && !b.exact {
		b.flushSpace('a', "a")
	}
	b.flushText()
	b.spans = append(b.spans, s)
	b.last = 'a'
}

func (b *spanBuilder) flushText() {
	if b.text.Len() > 0 {
		b.spans = append(b.spans, core.Span{Text: b.text.String()})
		b.text.Reset()
	}
}

// finish returns the spans. When mark is not empty and the text ends without
// punctuation, mark is added.
func (b *spanBuilder) finish(mark string) []core.Span {
	if mark != "" && b.last != 0 && !b.endsWithTag() && !b.punctuated() {
		b.text.WriteString(mark)
	}
	b.flushText()
	return b.spans
}

func (b *spanBuilder) endsWithTag() bool {
	return b.text.Len() == 0 && len(b.spans) > 0 && b.spans[len(b.spans)-1].Tag != ""
}

func (b *spanBuilder) punctuated() bool {
	s := strings.TrimRightFunc(b.text.String(), isCloser)
	r := lastRune(s)
	return endsSentence(r) || isPause(r)
}

// rendered is a piece in its spoken form.
type rendered struct {
	extent
	spans []core.Span
	chars int
}

// render turns source bytes into spans. mark closes text that has no
// punctuation of its own.
func (p *planner) render(e extent, lineStart bool, mark string) rendered {
	b := spanBuilder{exact: !p.o.Tidy}
	if b.exact {
		mark = ""
	}
	text := stretch{lineStart: lineStart}
	for i := p.itemAt(e.from); i < len(p.items) && p.items[i].from < e.to; i++ {
		it := p.items[i]
		switch it.Kind {
		case KindTag:
			p.renderText(&b, &text)
			if p.o.KeepTags {
				b.add(it.Source)
				continue
			}
			b.space = true
			if tag, _ := modelTag(p.o.Spec, it.Tag); tag != nil {
				b.special(core.Span{Tag: tag.Text})
				b.space = true
			}
		case KindPhonetic:
			if p.phonemes {
				text.give(it.Word, core.Span{IPA: it.IPA, Word: it.Word})
			} else {
				text.give(it.Word, core.Span{Text: it.Word})
			}
		case KindText:
			p.applyList(&text, p.src[max(it.from, e.from):min(it.to, e.to)])
		}
	}
	p.renderText(&b, &text)
	r := rendered{extent: e, spans: b.finish(mark)}
	r.chars = spokenLength(r.spans)
	return r
}

// stretch is text between two tags on its way to the tidying. In place of every
// word whose sound the person gave stands another word, so that the rules see
// that there is one: "Dr. Siobhan" is a doctor. The sounds follow afterwards.
type stretch struct {
	text      strings.Builder
	lineStart bool
	given     []core.Span
}

// A stand-in is "Qq" or "qq" and the number of the word, with ten letters of the
// Deseret alphabet for its digits. Nobody types those.
const standInZero = '\U00010428'

var reStandIn = regexp.MustCompile(`[Qq]q([\x{10428}-\x{10431}]+)`)

func (s *stretch) give(word string, sound core.Span) {
	standIn := "qq"
	if unicode.IsUpper(firstRune(word)) {
		standIn = "Qq"
	}
	s.text.WriteString(standIn)
	for _, digit := range strconv.Itoa(len(s.given)) {
		s.text.WriteRune(standInZero + digit - '0')
	}
	s.given = append(s.given, sound)
}

// sound returns what the digits of a stand-in stand for.
func (s *stretch) sound(digits string) core.Span {
	n, err := strconv.Atoi(strings.Map(func(r rune) rune { return r - standInZero + '0' }, digits))
	if err != nil || n >= len(s.given) { // typed after all
		return core.Span{Text: digits}
	}
	return s.given[n]
}

// applyList adds source text, with the words of the pronunciation list replaced.
func (p *planner) applyList(text *stretch, s string) {
	if p.o.Tidy {
		s = cleanHidden(s)
	}
	p.personal.each(s, func(plain string, entry *core.Pronunciation, word string) {
		text.text.WriteString(plain)
		switch {
		case entry == nil:
		case entry.IPA != "" && p.phonemes:
			text.give(word, core.Span{IPA: strings.Trim(strings.TrimSpace(entry.IPA), "/[]"), Word: word})
		case entry.Say != "":
			text.give(word, core.Span{Text: entry.Say})
		default:
			text.text.WriteString(word)
		}
	})
}

// renderText tidies the text collected so far and empties it.
func (p *planner) renderText(b *spanBuilder, text *stretch) {
	s := p.tidy(text.text.String(), text.lineStart)
	for len(text.given) > 0 {
		m := reStandIn.FindStringSubmatchIndex(s)
		if m == nil {
			break
		}
		span := text.sound(s[m[2]:m[3]])
		b.add(s[:m[0]])
		s = s[m[1]:]
		if span.IPA == "" {
			b.add(span.Text)
			continue
		}
		if ending := rePossessive.FindString(s); ending != "" && p.lang.english() {
			span.IPA, span.Word = withS(span.IPA), span.Word+ending
			s = s[len(ending):]
		}
		b.special(span)
	}
	b.add(s)
	*text = stretch{}
}

var rePossessive = regexp.MustCompile(`^['’]?[sS]\b`)

// withS adds the sound of "'s", which depends on the last sound: Pat's, Ann's,
// Liz's.
func withS(ipa string) string {
	ipa = strings.TrimRight(ipa, " .")
	last := rune(0)
	for _, r := range ipa {
		if unicode.IsLetter(r) && !unicode.Is(unicode.Lm, r) { // no marks for length or stress
			last = r
		}
	}
	switch {
	case strings.ContainsRune("szʃʒʧʤʂʐɕʑ", last):
		return ipa + "ɪz"
	case strings.ContainsRune("ptkfθcqxχ", last):
		return ipa + "s"
	}
	return ipa + "z"
}

func (p *planner) tidy(s string, lineStart bool) string {
	if !p.o.Tidy || s == "" {
		return s
	}
	s = cleanMarkup(s, lineStart, p.lang.english())
	switch {
	case p.lang.english():
		s = tidyEnglish(s, p.lang)
	case p.spellNumbers:
		s = numbers.Spell(s, p.o.Language)
	}
	return s
}

func spokenLength(spans []core.Span) int {
	n := 0
	for _, s := range spans {
		n += utf8.RuneCountInString(s.Text) + utf8.RuneCountInString(s.Word) + utf8.RuneCountInString(s.Tag)
	}
	return n
}

// speakable reports whether there is anything to say besides punctuation.
func speakable(spans []core.Span) bool {
	for _, s := range spans {
		if s.Tag != "" || s.IPA != "" || strings.IndexFunc(s.Text, isWordRune) >= 0 {
			return true
		}
	}
	return false
}

// join puts a sentence behind the text of the same section. Text that is not
// tidied is taken from the source again, to keep what stood between the two.
func (p *planner) join(a, b rendered) rendered {
	e := extent{a.from, b.to}
	if !p.o.Tidy {
		return p.render(e, false, "")
	}
	spans := joinSpans(slices.Clone(a.spans), b.spans)
	return rendered{extent: e, spans: spans, chars: spokenLength(spans)}
}

// joinSpans appends b to a, with a space where the script uses one.
func joinSpans(a, b []core.Span) []core.Span {
	if len(a) == 0 || len(b) == 0 {
		return append(a, b...)
	}
	last := &a[len(a)-1]
	sep := " "
	if isWide(lastRune(last.Text)) {
		sep = ""
	}
	if last.Text == "" {
		if b[0].Text == "" {
			return append(append(a, core.Span{Text: sep}), b...)
		}
		a = append(a, core.Span{Text: sep + b[0].Text})
		return append(a, b[1:]...)
	}
	last.Text += sep + b[0].Text
	if b[0].Text != "" {
		b = b[1:]
	}
	return append(a, b...)
}
