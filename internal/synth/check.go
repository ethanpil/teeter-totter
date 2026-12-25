package synth

import (
	"log/slog"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/text"
)

// size is the disk space of a clip in bytes.
type size struct {
	file int64
	work int64 // the file and the kept sections
}

func (r *Runner) sizeOf(p *plan) size {
	return sizeFor(p.spec, p.req, p.settings, estimate(p.spec, p.req, p.sections))
}

// estimate guesses the length of a clip in seconds.
func estimate(spec *core.ModelSpec, req core.SynthRequest, sections []text.Section) float64 {
	return text.Estimate(sections, req.Language, speed(spec, req.Settings), req.Settings[sentencePause])
}

func sizeFor(spec *core.ModelSpec, req core.SynthRequest, s core.Settings, seconds float64) size {
	const wavHeader, bytesPerSample = 44, 2
	rate := spec.SampleRate
	if v := spec.Voice(req.Voice); v != nil && v.SampleRate > 0 {
		rate = v.SampleRate
	}
	wav := int64(seconds*float64(rate)*bytesPerSample) + wavHeader
	out := size{file: wav}
	if req.Format == "mp3" {
		out.file = int64(seconds * float64(s.MP3Bitrate) * 1000 / 8)
	}
	out.work = out.file
	if s.KeepSections {
		out.work += wav
	}
	return out
}

// Check looks at a text while it is being typed. The model need not be
// installed.
func (r *Runner) Check(req core.SynthRequest) (core.CheckResult, error) {
	spec, err := r.opt.Catalog.Model(req.Model)
	if err != nil {
		return core.CheckResult{}, err
	}
	settings := r.opt.Settings()
	req = complete(spec, req, settings)
	sections, issues := text.Review(req.Text, textOptions(spec, req, settings))
	out := core.CheckResult{
		Issues:    issues,
		Preview:   text.Preview(sections),
		Sections:  len(sections),
		AudioSecs: estimate(spec, req, sections),
	}
	if out.Issues == nil {
		out.Issues = []core.Issue{}
	}
	choice := core.Choice{Variant: req.Variant, Language: req.Language, Voice: req.Voice}
	loaded, _ := r.Loaded()
	out.SpentSecs, out.Measured = r.opt.Fit.Estimate(spec, choice, out.AudioSecs, loaded != spec.ID)
	need := sizeFor(spec, req, settings, out.AudioSecs)
	out.FileBytes, out.WorkBytes = need.file, need.work
	r.checkSpace(&out)
	return out, nil
}

// checkSpace leaves the warning out when the history folder cannot be reached:
// that has its own message when a clip is made.
func (r *Runner) checkSpace(out *core.CheckResult) {
	free, err := r.opt.FreeDisk(r.opt.Library.Dir())
	if err != nil {
		slog.Debug("free space unknown", "error", err)
		out.FreeBytes, out.Fits = -1, true
		return
	}
	out.FreeBytes = int64(free)
	out.Fits = out.WorkBytes+diskSpare <= out.FreeBytes
}
