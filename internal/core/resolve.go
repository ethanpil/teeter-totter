package core

import "slices"

func matches(filter []string, v string) bool {
	return len(filter) == 0 || slices.Contains(filter, v)
}

// Needed lists the files a choice requires.
func (m *ModelSpec) Needed(c Choice) []File {
	var out []File
	for _, f := range m.Files {
		if matches(f.Variants, c.Variant) && matches(f.Languages, c.Language) && matches(f.Voices, c.Voice) && (c.Cloning || !f.Cloning) {
			out = append(out, f)
		}
	}
	return out
}

func (m *ModelSpec) Variant(id string) *Variant {
	for i := range m.Variants {
		if m.Variants[i].ID == id {
			return &m.Variants[i]
		}
	}
	return nil
}

func (m *ModelSpec) Voice(id string) *Voice {
	for i := range m.Voices {
		if m.Voices[i].ID == id {
			return &m.Voices[i]
		}
	}
	return nil
}

func (m *ModelSpec) Language(code string) *Language {
	for i := range m.Languages {
		if m.Languages[i].Code == code {
			return &m.Languages[i]
		}
	}
	return nil
}

func (m *ModelSpec) Control(id string) *Control {
	for i := range m.Controls {
		if m.Controls[i].ID == id {
			return &m.Controls[i]
		}
	}
	return nil
}

// Default is the value of a control that nobody has touched. A voice may have its
// own, and so may a variant.
func (m *ModelSpec) Default(c *Control, variant, voice string) float64 {
	if v := m.Voice(voice); v != nil {
		if d, ok := v.Defaults[c.ID]; ok {
			return d
		}
	}
	if v := m.Variant(variant); v != nil {
		if d, ok := v.Defaults[c.ID]; ok {
			return d
		}
	}
	return c.Default
}

// Speaks reports whether a variant exists for a language.
func (v *Variant) Speaks(language string) bool { return matches(v.Languages, language) }

// DesignsVoice reports whether the instruction describes the voice itself. There is
// no ready-made voice to choose then.
func (m *ModelSpec) DesignsVoice(variant string) bool {
	v := m.Variant(variant)
	return m.Capabilities.VoiceDesign || v != nil && v.VoiceDesign
}

// Suits reports whether a processor with these features runs a variant well.
func (v *Variant) Suits(features []string) bool {
	return len(v.Needs) == 0 || slices.ContainsFunc(v.Needs, func(f string) bool { return slices.Contains(features, f) })
}

// Speaks reports whether a voice can be used for a language.
func (v *Voice) Speaks(language string) bool { return matches(v.Languages, language) }
