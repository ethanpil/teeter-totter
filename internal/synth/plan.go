package synth

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/text"
)

// sentencePause is the control of models that add silence between the sentences
// of a section. The same silence then belongs between sections, or a long text
// would have an uneven rhythm.
const sentencePause = "sentence_silence"

// Controls for how a text is divided into sections, for models that read a whole
// section in one go: the silence between two of them, and their greatest length
// in characters.
const (
	sectionPause  = "section_silence"
	sectionLength = "section_length"
)

// plan is a checked request, with the settings of the moment it was made.
type plan struct {
	spec      *core.ModelSpec
	engine    core.EngineType
	req       core.SynthRequest // every control has a value
	choice    core.Choice
	voiceName string
	clone     *core.Clone // instead of a voice
	settings  core.Settings
	sections  []text.Section
}

// newPlan checks a request and splits its text.
func (r *Runner) newPlan(req core.SynthRequest) (*plan, error) {
	spec, err := r.opt.Catalog.Model(req.Model)
	if err != nil {
		return nil, err
	}
	engine, ok := core.EngineByName(spec.Engine)
	if !ok {
		return nil, core.Userf(nil, "This version of the app cannot run %s.", spec.Name)
	}
	if req.Clone != "" && !spec.Capabilities.Cloning {
		return nil, r.cannotClone(spec)
	}
	if err := checkRequest(spec, req); err != nil {
		return nil, err
	}
	p := &plan{spec: spec, engine: engine, settings: r.opt.Settings()}
	p.req = complete(spec, req, p.settings)
	p.choice = choiceOf(p.req)
	p.voiceName = voiceName(spec, p.req)
	if err := r.findClone(p); err != nil {
		return nil, err
	}
	p.sections = text.Plan(req.Text, textOptions(spec, p.req, p.settings))
	if len(p.sections) == 0 {
		return nil, core.Userf(nil, "There is nothing to read aloud. Type or paste some text first.")
	}
	return p, nil
}

func choiceOf(req core.SynthRequest) core.Choice {
	return core.Choice{Variant: req.Variant, Language: req.Language, Voice: req.Voice, Cloning: req.Clone != ""}
}

// findClone looks up the recording of a cloned voice. It is done again before
// the work begins, because the voice can be deleted while a job waits.
func (r *Runner) findClone(p *plan) error {
	if p.req.Clone == "" {
		return nil
	}
	c, name, err := r.opt.Clone(p.req.Clone)
	if err != nil {
		return err
	}
	p.clone, p.voiceName = &c, ownName(p.spec, name)
	return nil
}

// ownName tells a copied voice apart from a ready-made one with the same name.
func ownName(spec *core.ModelSpec, name string) string {
	if slices.ContainsFunc(spec.Voices, func(v core.Voice) bool { return strings.EqualFold(v.Name, name) }) {
		return name + " (my voice)"
	}
	return name
}

func (r *Runner) cannotClone(spec *core.ModelSpec) error {
	var able []string
	for _, m := range r.opt.Catalog.Models() {
		if m.Capabilities.Cloning {
			able = append(able, m.Name)
		}
	}
	if len(able) == 0 {
		return core.Userf(nil, "%s cannot copy voices. Choose one of its ready-made voices.", spec.Name)
	}
	return core.Userf(nil, "%s cannot copy voices. Choose one of its ready-made voices, or use %s.", spec.Name, strings.Join(able, " or "))
}

// checkRequest refuses what the model cannot do. The screen only offers what
// is possible, but requests also come from old clips.
func checkRequest(spec *core.ModelSpec, req core.SynthRequest) error {
	language := spec.Language(req.Language)
	voice := spec.Voice(req.Voice)
	can := spec.Capabilities
	switch {
	case spec.Variant(req.Variant) == nil:
		return core.Userf(nil, "%s no longer has the version %q. Choose another one.", spec.Name, req.Variant)
	case language == nil:
		return core.Userf(nil, "%s does not speak this language (%s).", spec.Name, req.Language)
	case req.Clone != "":
		return nil
	case can.VoiceDesign && strings.TrimSpace(req.Instruction) == "":
		return core.Userf(nil, "Describe the voice you want first.")
	case len(req.Blend) > 0:
		return checkBlend(spec, req.Blend)
	case can.VoiceDesign:
		return nil
	case req.Voice == "":
		return core.Userf(nil, "Choose a voice first.")
	case voice == nil:
		return core.Userf(nil, "%s has no voice called %q. Choose another voice.", spec.Name, req.Voice)
	case !voice.Speaks(req.Language):
		return core.Userf(nil, "%s does not speak %s. Choose another voice or language.", voice.Name, language.Name)
	}
	return nil
}

func checkBlend(spec *core.ModelSpec, blend []core.VoiceMix) error {
	if !spec.Capabilities.Blend {
		return core.Userf(nil, "%s cannot blend voices.", spec.Name)
	}
	for _, m := range blend {
		if spec.Voice(m.Voice) == nil {
			return core.Userf(nil, "%s has no voice called %q. Choose another voice for the blend.", spec.Name, m.Voice)
		}
		if !(m.Weight > 0) || math.IsInf(m.Weight, 0) {
			return core.Userf(nil, "Every voice of a blend needs a share above 0.")
		}
	}
	return nil
}

// complete gives every control a possible value, and leaves out what the model
// does not use.
func complete(spec *core.ModelSpec, req core.SynthRequest, s core.Settings) core.SynthRequest {
	if req.Clone != "" {
		req.Voice, req.Blend = "", nil
	}
	voice := spec.Voice(req.Voice)
	values := make(map[string]float64, len(spec.Controls))
	for i := range spec.Controls {
		c := &spec.Controls[i]
		def := c.Default
		if voice != nil {
			if v, ok := voice.Defaults[c.ID]; ok {
				def = v
			}
		}
		v, given := req.Settings[c.ID]
		if !given {
			v = def
		}
		values[c.ID] = possible(c, v, def)
	}
	req.Settings = values
	if voice == nil || !slices.ContainsFunc(voice.Speakers, func(s core.Speaker) bool { return s.ID == req.Speaker }) {
		req.Speaker = 0
		if voice != nil && len(voice.Speakers) > 0 {
			req.Speaker = voice.Speakers[0].ID
		}
	}
	if !spec.Capabilities.Instructions && !spec.Capabilities.VoiceDesign {
		req.Instruction = ""
	}
	if req.Format != "mp3" && req.Format != "wav" {
		req.Format = s.Format
	}
	return req
}

func possible(c *core.Control, v, def float64) float64 {
	switch {
	case math.IsNaN(v):
		return def
	case c.Type == "range":
		return min(max(v, c.Min), c.Max)
	case c.Type == "toggle" && v != 0 && v != 1,
		c.Type == "select" && !slices.ContainsFunc(c.Options, func(o core.Option) bool { return o.Value == v }):
		return def
	}
	return v
}

func textOptions(spec *core.ModelSpec, req core.SynthRequest, s core.Settings) text.Options {
	own := *spec
	for _, id := range []string{sentencePause, sectionPause} {
		if gap, ok := req.Settings[id]; ok {
			own.Chunk.Gap = gap
		}
	}
	if length, ok := req.Settings[sectionLength]; ok {
		own.Chunk.Max = min(own.Chunk.Max, int(length))
	}
	return text.Options{
		Spec: &own, Language: req.Language, Voice: req.Voice,
		Tidy: req.Tidy, KeepTags: req.KeepTags, NoGaps: s.NoGaps, Pronunciations: s.Pronunciations,
	}
}

// speed is the value of the control that stands for the pace, 1 being normal.
func speed(spec *core.ModelSpec, settings map[string]float64) float64 {
	for _, c := range spec.Controls {
		if c.Shared == "speed" {
			return settings[c.ID]
		}
	}
	return 1
}

// voiceName is what the history shows: "Heart", "VCTK (p225)" or
// "Heart 60 %, Bella 40 %".
func voiceName(spec *core.ModelSpec, req core.SynthRequest) string {
	if len(req.Blend) > 0 {
		total := 0.0
		for _, m := range req.Blend {
			total += m.Weight
		}
		parts := make([]string, len(req.Blend))
		for i, m := range req.Blend {
			parts[i] = fmt.Sprintf("%s %.0f %%", spec.Voice(m.Voice).Name, 100*m.Weight/total)
		}
		return strings.Join(parts, ", ")
	}
	voice := spec.Voice(req.Voice)
	if voice == nil {
		return "Described voice"
	}
	for _, s := range voice.Speakers {
		if s.ID == req.Speaker && len(voice.Speakers) > 1 {
			return fmt.Sprintf("%s (%s)", voice.Name, s.Name)
		}
	}
	return voice.Name
}

// checkFiles refuses a request whose model files are not all there.
func (r *Runner) checkFiles(ctx context.Context, p *plan) error {
	missing := map[string]int64{}
	for _, voice := range p.voices() {
		choice := p.choice
		choice.Voice = voice
		files, err := r.opt.Catalog.Missing(ctx, p.spec.ID, choice)
		if err != nil {
			return err
		}
		for _, f := range files {
			missing[f.Path] = f.Bytes
		}
	}
	var bytes int64
	for _, n := range missing {
		bytes += n
	}
	if bytes > 0 {
		return core.Userf(nil, "%s is not completely downloaded for this choice: %s are missing. Download them first.", p.spec.Name, core.Size(bytes))
	}
	return nil
}

func (p *plan) voices() []string {
	if len(p.req.Blend) == 0 {
		return []string{p.choice.Voice}
	}
	var out []string
	for _, m := range p.req.Blend {
		out = append(out, m.Voice)
	}
	return out
}

func (p *plan) input(s text.Section, seed int64) core.Input {
	return core.Input{
		Spans: s.Spans, Language: p.req.Language, Voice: p.req.Voice, Speaker: p.req.Speaker,
		Blend: p.req.Blend, Clone: p.clone, Instruction: p.req.Instruction, Settings: p.req.Settings, Seed: seed,
		KeepSilence: p.settings.KeepSilence,
	}
}

// describe lists everything that was passed to the model, for the Debug tab
// and the details inside an MP3 file.
func (p *plan) describe() string {
	parts := []string{
		"Model: " + p.spec.Name + ", " + p.spec.Variant(p.choice.Variant).Label,
		"Voice: " + p.voiceName,
		"Language: " + p.spec.Language(p.choice.Language).Name,
	}
	for _, c := range p.spec.Controls {
		parts = append(parts, c.Label+": "+controlText(c, p.req.Settings[c.ID]))
	}
	if p.req.Instruction != "" {
		parts = append(parts, "Instructions: "+p.req.Instruction)
	}
	return strings.Join(parts, "\n")
}

func controlText(c core.Control, v float64) string {
	switch {
	case c.Type == "toggle" && v == 0:
		return "off"
	case c.Type == "toggle":
		return "on"
	}
	for _, o := range c.Options {
		if o.Value == v {
			return o.Label
		}
	}
	return strings.TrimSpace(fmt.Sprintf("%g %s", math.Round(v*1000)/1000, c.Unit))
}
