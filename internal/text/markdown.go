package text

import (
	"html"
	"regexp"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	mdtext "github.com/yuin/goldmark/text"
)

// StripMarkdown turns a Markdown document into plain text for the editor. All
// words are kept, code included; links keep their text and pictures their
// description. Our own markup, such as [laugh], is left alone.
func StripMarkdown(src string) string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = frontMatter.ReplaceAllString(src, "")
	source := []byte(src)
	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote))
	s := stripper{source: source}
	s.blocks(md.Parser().Parse(mdtext.NewReader(source)))
	return strings.TrimSpace(tooManyLines.ReplaceAllString(s.out.String(), "\n\n"))
}

var (
	// frontMatter is a block of "key: value" lines at the very start. Every line
	// has to look like one, because other text between two rules has to stay. A
	// first key with a capital is more often a speaker or "Note:".
	frontMatter = regexp.MustCompile(`\A---[ \t]*\n(?:["']?[a-z][\w-]*["']?|Title|Author|Date|Tags)` + metadataValue +
		`(?:["']?[\w-]+["']?` + metadataValue + `|[ \t]+[^\n]*\n|- [^\n]*\n|#[^\n]*\n|[\]}]\n|\n)*?(?:---|\.\.\.)[ \t]*(?:\n|\z)`)
	tooManyLines = regexp.MustCompile(`\n{3,}`)
)

const metadataValue = `:(?:[ \t][^\n]*)?\n`

type stripper struct {
	source []byte
	out    strings.Builder
}

func (s *stripper) blocks(parent ast.Node) {
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		s.block(n)
	}
}

func (s *stripper) block(n ast.Node) {
	switch n := n.(type) {
	case *ast.ThematicBreak:
	case *ast.HTMLBlock:
		s.paragraph(emptyLines.ReplaceAllString(plainHTML(s.lines(n)), "\n"))
	case *ast.CodeBlock, *ast.FencedCodeBlock:
		s.paragraph(s.lines(n))
	case *ast.TextBlock: // a line of a tight list
		s.out.WriteString(s.inline(n) + "\n")
	case *ast.Paragraph, *ast.Heading:
		s.paragraph(s.inline(n))
	case *ast.List:
		s.list(n)
	case *extast.Table:
		s.table(n)
	default:
		s.blocks(n)
	}
}

func (s *stripper) paragraph(text string) {
	if text = strings.Trim(text, "\n"); text != "" {
		s.out.WriteString(text + "\n\n")
	}
}

func (s *stripper) list(n *ast.List) {
	s.blocks(n)
	if parent := n.Parent(); parent == nil || parent.Kind() != ast.KindListItem {
		s.out.WriteString("\n")
	}
}

// table writes one line per row, with commas between the cells.
func (s *stripper) table(t *extast.Table) {
	for row := t.FirstChild(); row != nil; row = row.NextSibling() {
		var cells []string
		for c := row.FirstChild(); c != nil; c = c.NextSibling() {
			if text := strings.TrimSpace(s.inline(c)); text != "" {
				cells = append(cells, strings.ReplaceAll(text, "\n", " "))
			}
		}
		if len(cells) > 0 {
			line := strings.Join(cells, ", ")
			if !closed(line) {
				line += "."
			}
			s.out.WriteString(line + "\n")
		}
	}
	s.out.WriteString("\n")
}

func (s *stripper) lines(n ast.Node) string {
	var b strings.Builder
	for i := range n.Lines().Len() {
		line := n.Lines().At(i)
		b.Write(line.Value(s.source))
	}
	if block, ok := n.(*ast.HTMLBlock); ok && block.HasClosure() { // its last line is kept apart
		b.Write(block.ClosureLine.Value(s.source))
	}
	return b.String()
}

func (s *stripper) inline(parent ast.Node) string {
	var b strings.Builder
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch n := n.(type) {
		case *ast.Text:
			b.WriteString(plainText(string(n.Segment.Value(s.source))))
			if (n.SoftLineBreak() || n.HardLineBreak()) && !strings.HasSuffix(b.String(), "\n") { // no second one after <br>
				b.WriteByte('\n')
			}
		case *ast.String:
			b.Write(n.Value)
		case *ast.CodeSpan:
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					b.Write(t.Segment.Value(s.source))
				}
			}
		case *ast.AutoLink:
			b.Write(n.Label(s.source))
		case *ast.RawHTML:
			b.WriteString(s.rawHTML(n))
		case *ast.Link:
			b.WriteString(s.link(n))
		case *extast.FootnoteLink, *extast.FootnoteBacklink, *extast.TaskCheckBox:
		default:
			b.WriteString(s.inline(n))
		}
	}
	return b.String()
}

// link keeps [word](/ipa/), which looks like a link but is our own markup.
func (s *stripper) link(n *ast.Link) string {
	text, target := s.inline(n), string(n.Destination)
	if looksPhonetic(target) {
		return "[" + text + "](" + target + ")"
	}
	return text
}

func looksPhonetic(target string) bool {
	return len(target) > 2 && target[0] == '/' && target[len(target)-1] == '/' && strings.Count(target, "/") == 2 &&
		strings.IndexFunc(target, func(r rune) bool { return r > unicode.MaxASCII }) >= 0
}

// rawHTML keeps tags such as <laugh>, which are ours, and drops real HTML.
func (s *stripper) rawHTML(n *ast.RawHTML) string {
	var b strings.Builder
	for i := range n.Segments.Len() {
		part := n.Segments.At(i)
		b.Write(part.Value(s.source))
	}
	return plainHTML(b.String())
}

var escapes = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")

func plainText(s string) string {
	if strings.IndexByte(s, '\\') >= 0 {
		s = escapes.ReplaceAllString(s, "$1")
	}
	return html.UnescapeString(s)
}

var (
	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	emptyLines  = regexp.MustCompile(`\n\s*\n`)
	// lineTags begin or end a line.
	lineTags = wordSet(`article aside blockquote br caption center dd details div dl dt figcaption figure footer form h1 h2
		h3 h4 h5 h6 header hr li main nav ol option p pre section summary table td th title tr ul`)
)

func plainHTML(s string) string {
	s = htmlComment.ReplaceAllString(s, "")
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '<' {
			if n := htmlTag(s[i:]); n > 0 {
				if lineTags[tagName(s[i:i+n])] {
					b.WriteByte('\n')
				}
				i += n
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return html.UnescapeString(b.String())
}
