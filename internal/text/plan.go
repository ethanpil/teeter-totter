package text

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const (
	defaultTarget = 200
	defaultMax    = 400
	smallestMax   = 40
	// paragraphGap is the shortest silence between two paragraphs, in seconds.
	paragraphGap = 0.4
)

// Plan turns the text into sections that Engine.Speak can say one by one.
// Tidying, tags and the pronunciation list are applied. It returns nothing
// when there is nothing to say.
func Plan(src string, o Options) []Section {
	return newPlanner(src, o).sections()
}

type planner struct {
	o          Options
	lang       language
	src, shade string
	items      []Item
	tags       tagSet
	pos        *offsets
	personal   wordList // the person's own pronunciations
	phonemes   bool
	// spellNumbers is for models that cannot read digits. They ask for it with
	// "spellNumbers": true in the options of their description.
	spellNumbers bool
	target, max  int
	long         []longSentence // for Check
}

// longSentence is a sentence that Check should look at.
type longSentence struct {
	extent
	split bool // longer than the model takes
}

const longSentenceBytes = 180

func newPlanner(src string, o Options) *planner {
	src = strings.ToValidUTF8(src, string(replacementChar))
	p := &planner{o: o, lang: newLanguage(o.Language), src: src, pos: newOffsets(src)}
	p.tags = newTagSet(KnownTags(o.Spec))
	p.items = parse(src, p.tags, p.pos)
	p.shade = shadow(src, p.items)
	p.personal = newWordList(o.Pronunciations, p.lang)
	p.target, p.max = defaultTarget, defaultMax
	if s := o.Spec; s != nil {
		p.phonemes = s.Capabilities.Phonemes
		p.spellNumbers = s.Options["spellNumbers"] == true
		if s.Chunk.Max >= smallestMax {
			p.max = s.Chunk.Max
		}
		if s.Chunk.Target > 0 {
			p.target = s.Chunk.Target
		}
		if l := s.Language(o.Language); l != nil && l.ChunkMax >= smallestMax {
			p.max = min(p.max, l.ChunkMax)
		}
	}
	p.target = min(p.target, p.max)
	return p
}

func (p *planner) itemAt(b int) int {
	return sort.Search(len(p.items), func(i int) bool { return p.items[i].to > b })
}

func (p *planner) sections() []Section {
	g := grouper{p: p}
	for _, piece := range p.lang.pieces(p.shade, p.items) {
		for _, r := range p.fit(piece) {
			g.add(r)
		}
		g.close(piece)
	}
	return g.finish()
}

// fit renders a piece, in several parts when it is longer than the model takes.
func (p *planner) fit(pc piece) []rendered {
	if pc.from == pc.to {
		return nil
	}
	mark := p.lang.fullStop()
	if pc.end == endCut {
		mark = p.lang.comma()
	}
	r := p.render(pc.extent, pc.lineStart, mark)
	if !speakable(r.spans) {
		return nil
	}
	if pc.to-pc.from >= longSentenceBytes {
		p.long = append(p.long, longSentence{pc.extent, r.chars > p.max})
	}
	if r.chars <= p.max {
		return []rendered{r}
	}
	return p.split(r, pc.lineStart, mark)
}

// split cuts a sentence that is too long, at clauses if it can. The lengths of
// the parts are guessed from the whole, then checked.
func (p *planner) split(whole rendered, lineStart bool, mark string) []rendered {
	var out []rendered
	e := whole.extent
	perByte := float64(whole.chars) / float64(e.to-e.from)
	for {
		left := perByte * float64(e.to-e.from)
		if left <= float64(p.max) {
			break
		}
		parts := max(2, math.Ceil(left/(0.8*float64(p.max))))
		ideal := int(float64(e.to-e.from) / parts)
		cut := p.bestCut(extent{e.from, min(e.to, e.from+4*ideal)}, ideal)
		if cut == 0 {
			cut = p.bestCut(e, ideal)
		}
		if cut == 0 {
			break
		}
		head := p.render(trimmed(p.shade, extent{e.from, cut}), lineStart, p.lang.comma())
		out = p.appendFitting(out, head, lineStart, p.lang.comma())
		e.from = cut + blanks(p.shade[cut:e.to])
		lineStart = false
	}
	return p.appendFitting(out, p.render(e, lineStart, mark), lineStart, mark)
}

func (p *planner) appendFitting(out []rendered, r rendered, lineStart bool, mark string) []rendered {
	switch {
	case !speakable(r.spans):
		return out
	case r.chars <= p.max:
		return append(out, r)
	case p.bestCut(r.extent, (r.to-r.from)/2) > 0:
		return append(out, p.split(r, lineStart, mark)...)
	}
	return append(out, hardSplit(r, p.max)...)
}

// bestCut finds a place near from+ideal to cut a sentence: after a sentence
// mark or semicolon, else a comma, else between words. 0 means there is none.
func (p *planner) bestCut(e extent, ideal int) int {
	const kinds = 5
	s := p.shade
	var best [kinds]int
	want := e.from + ideal
	better := func(cut, old int) bool { return old == 0 || abs(cut-want) < abs(old-want) }
	before := rune(0)
	for i := e.from; i < e.to; {
		r, n := utf8.DecodeRuneInString(s[i:e.to])
		kind := cutKind(before, r, s[i+n:e.to])
		if kind == 0 && before == '.' && !strings.HasSuffix(s[e.from:i], "..") && p.lang.isAbbreviation(s[:i-1], e.from, strings.TrimLeftFunc(s[i:e.to], isBlank)) {
			kind = kinds - 1
		}
		if kind >= 0 && i > e.from && better(i, best[kind]) {
			best[kind] = i
		}
		before = r
		i += n
	}
	for _, cut := range best[:kinds-2] { // clauses only when they are not far off
		if cut > e.from+ideal/2 && cut < want+ideal/3 {
			return cut
		}
	}
	for _, cut := range append(best[kinds-2:], best[:kinds-2]...) {
		if cut > 0 {
			return cut
		}
	}
	return 0
}

// cutKind rates the place between before and r, 0 being the best; -1 means no
// cut is possible.
func cutKind(before, r rune, rest string) int {
	switch {
	case unicode.IsSpace(r):
		next := firstRune(strings.TrimLeftFunc(rest, unicode.IsSpace))
		switch {
		case next == 0 || isPause(next) || unicode.IsSpace(before):
			return -1
		case endsSentence(before) || before == ';':
			return 0
		case isPause(before):
			return 1
		case isCloser(before) || isOpener(next):
			return 2
		case unicode.IsDigit(before) || unicode.IsDigit(next): // "5 km", "March 5"
			return 4 // also for "Dr. Smith", see bestCut
		}
		return 3
	case isUnspaced(before) && !unicode.IsMark(r) && !isPause(r) && !isCloser(r) && !endsSentence(r):
		switch {
		case endsSentence(before):
			return 0
		case isPause(before):
			return 1
		case isUnspaced(r) && !isOpener(before):
			return 3
		}
	}
	return -1
}

func abs(n int) int { return max(n, -n) }

// hardSplit cuts spoken text that has no usable gap in the source, such as one
// very long word or web address.
func hardSplit(r rendered, limit int) []rendered {
	var out []rendered
	part := rendered{extent: r.extent}
	flush := func() {
		if speakable(part.spans) {
			out = append(out, part)
		}
		part = rendered{extent: r.extent}
	}
	for _, s := range r.spans {
		if s.Text == "" {
			n := spokenLength([]core.Span{s})
			if part.chars+n > limit {
				flush()
			}
			part.spans, part.chars = append(part.spans, s), part.chars+n
			continue
		}
		for text := s.Text; text != ""; {
			head, tail := cutText(text, limit-part.chars, part.chars > 0)
			if head == "" && part.chars > 0 {
				flush()
				continue
			}
			part.spans = append(part.spans, core.Span{Text: head})
			part.chars += utf8.RuneCountInString(head)
			text = tail
			if tail != "" {
				flush()
			}
		}
	}
	flush()
	return out
}

// cutText takes at most limit characters from s, ending at a space when there
// is one. With whole set it returns nothing rather than cut inside a word.
func cutText(s string, limit int, whole bool) (head, tail string) {
	n, end, space := 0, 0, 0
	for i, r := range s {
		if n == limit {
			end = i
			break
		}
		if r == ' ' && i > 0 {
			space = i
		}
		n++
	}
	switch {
	case n < limit || end == 0 && n == limit && limit > 0:
		return s, ""
	case space > 0:
		return s[:space], strings.TrimLeft(s[space:], " ")
	case whole:
		return "", s
	}
	for end > 1 && !isStartOfLetter(s[end:]) { // keep accents with their letter
		_, back := utf8.DecodeLastRuneInString(s[:end])
		if end == back {
			break
		}
		end -= back
	}
	return s[:end], s[end:]
}

func isStartOfLetter(s string) bool {
	r := firstRune(s)
	return !unicode.IsMark(r) && !isHidden(r)
}

// grouper puts sentences together until a section has the size the model likes.
type grouper struct {
	p       *planner
	out     []Section
	current rendered
	started bool
	end     ending // strongest ending since the last sentence was added
	// The silence after the last finished section was typed, not a gap.
	typed   bool
	leading float64 // typed pauses before the first sentence
}

func (g *grouper) add(r rendered) {
	if g.started && r.from >= g.current.to {
		if joined := g.p.join(g.current, r); g.fits(joined, r) {
			g.current, g.end = joined, endCut
			return
		}
	}
	if g.started {
		g.flush(g.gap(), false)
	}
	g.current, g.started, g.end = r, true, endCut
}

// fits reports whether the section may grow to joined by adding r. A very short
// sentence may go over the target, since it would sound odd alone.
func (g *grouper) fits(joined, r rendered) bool {
	return joined.chars <= g.p.target || joined.chars <= g.p.max && r.chars <= g.p.target/8
}

// close ends a piece: a typed pause or the end of a paragraph finishes the
// section.
func (g *grouper) close(pc piece) {
	g.end = max(g.end, pc.end)
	switch {
	case pc.pause > 0:
		g.silence(pc.pause)
	case g.started && g.end == endParagraph && !g.p.o.FewSections && g.current.chars >= g.p.target/3:
		g.flush(g.gap(), false)
	}
}

func (g *grouper) silence(seconds float64) {
	switch last := len(g.out) - 1; {
	case g.started:
		g.flush(seconds, true)
	case last < 0:
		g.leading += seconds
	case g.typed:
		g.out[last].PauseAfter += seconds
	default:
		g.out[last].PauseAfter, g.typed = seconds, true
	}
}

func (g *grouper) flush(after float64, typed bool) {
	c, p := g.current, g.p
	g.out = append(g.out, Section{
		Source: p.src[c.from:c.to], Start: p.pos.at(c.from), End: p.pos.at(c.to),
		Spans: c.spans, Characters: c.chars, PauseAfter: after,
	})
	g.started, g.typed = false, typed
}

// gap is the silence after the current section when no pause was typed.
func (g *grouper) gap() float64 {
	if g.p.o.NoGaps {
		return 0
	}
	gap := 0.0
	if g.p.o.Spec != nil {
		gap = g.p.o.Spec.Chunk.Gap
	}
	switch g.end {
	case endCut:
		return 0
	case endParagraph:
		return max(2*gap, paragraphGap)
	}
	return gap
}

func (g *grouper) finish() []Section {
	if g.started {
		g.flush(0, false)
	}
	if len(g.out) == 0 {
		return nil
	}
	g.out[0].PauseBefore = g.leading
	if !g.typed { // no gap after the last word
		g.out[len(g.out)-1].PauseAfter = 0
	}
	return g.out
}
