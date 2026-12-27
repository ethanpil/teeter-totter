// Package text turns what a person typed into what a model can read. It is pure
// Go, uses no language model and never changes the text in the editor.
//
// Parse finds markup, Plan makes the sections that are spoken, Check finds
// things worth a warning. Positions are UTF-16 offsets, which is what the
// editor counts in.
package text

import (
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// Options says who will read the text.
type Options struct {
	Spec     *core.ModelSpec
	Language string // core.Language.Code
	Voice    string // core.Voice.ID
	// Tidy makes text easier to say. Without it the model gets the text as
	// typed, apart from tags, pauses and the pronunciation list.
	Tidy bool
	// KeepTags hands typed tags over as text instead of converting them.
	KeepTags bool
	// NoGaps leaves out the silence between sections, apart from typed pauses.
	NoGaps bool
	// FewSections keeps paragraphs together as long as a section has room, for
	// voices that may change with every section. The text check then warns about
	// a text with more than one.
	FewSections    bool
	Pronunciations []core.Pronunciation
}

// Section is one piece of text, small enough for one call of core.Engine.Speak.
type Section struct {
	Source     string      `json:"source"` // as typed
	Start      int         `json:"start"`
	End        int         `json:"end"`
	Spans      []core.Span `json:"spans"`
	Characters int         `json:"characters"` // length of the spoken text
	// Silence in seconds the app must add around the section. PauseAfter already
	// includes spec.chunk.gap where one belongs, so nothing else is to be added.
	PauseBefore float64 `json:"pauseBefore"`
	PauseAfter  float64 `json:"pauseAfter"`
}

// Text is the section as plain text, with tags in the model's own form.
func (s Section) Text() string { return core.Input{Spans: s.Spans}.Text() }

// Preview shows what the model receives, one section per line.
func Preview(sections []Section) string {
	lines := make([]string, len(sections))
	for i, s := range sections {
		lines[i] = s.Text()
	}
	return strings.Join(lines, "\n")
}
