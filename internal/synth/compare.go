package synth

import (
	"context"
	"errors"
	"fmt"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/fit"
	"github.com/ethanpil/teeter-totter/internal/library"
	"github.com/ethanpil/teeter-totter/internal/text"
)

// Compare queues one clip for each choice and returns the id of the comparison,
// which Cancel takes as well. With the id of an earlier comparison the clips are
// added to that one; "" begins a new one.
//
// Every choice reports with an update of its own. One that cannot be made fails
// at once and does not keep the others from being made.
func (r *Runner) Compare(group string, choices []core.CompareChoice) (string, error) {
	if err := checkPlaces(choices); err != nil {
		return "", err
	}
	if group == "" {
		group = library.NewID()
	}
	plans := make([]*plan, len(choices))
	for i, c := range choices {
		p, err := r.clipPlan(c.Request)
		if err != nil {
			u := core.JobUpdate{ID: library.NewID(), Group: group, Place: c.Place, Model: c.Request.Model}
			newProgress(r.opt.Notify, u).finish(nil, nil, forPeople(err))
			continue
		}
		p.group, p.place = group, c.Place
		plans[i] = p
	}
	for _, p := range plans {
		if p == nil {
			continue
		}
		if err := r.queueClip(library.NewID(), p); err != nil {
			return "", err
		}
	}
	return group, nil
}

func checkPlaces(choices []core.CompareChoice) error {
	if len(choices) == 0 {
		return core.Userf(nil, "Add a choice to compare first.")
	}
	taken := map[int]bool{}
	for _, c := range choices {
		if c.Place < 1 || c.Place > core.MaxCompare || taken[c.Place] {
			return fmt.Errorf("synth: bad place %d in a comparison", c.Place)
		}
		taken[c.Place] = true
	}
	return nil
}

// Outlook tells whether a clip can be made, and if not, what is in the way. The
// first thing in the way is told, and a missing text last, so that a setup can
// be looked at without any text.
func (r *Runner) Outlook(ctx context.Context, req core.SynthRequest) (core.Outlook, error) {
	out := core.Outlook{Notes: []string{}, SpentSecs: -1}
	stopped := func(t core.Trouble, err error) (core.Outlook, error) {
		var known *core.UserError
		if !errors.As(err, &known) {
			return out, err
		}
		out.Trouble, out.Problem = t, known.Message
		return out, nil
	}

	spec, err := r.opt.Catalog.Model(req.Model)
	if err != nil {
		return stopped(core.TroubleModel, err)
	}
	out.ModelName = spec.Name
	if _, ok := core.EngineByName(spec.Engine); !ok {
		return stopped(core.TroubleModel, cannotRun(spec))
	}
	p, err := r.planVoice(req)
	if errors.Is(err, errNoDescription) {
		return stopped(core.TroubleDescribe, err)
	}
	if err != nil {
		return stopped(core.TroubleChoice, err)
	}
	out.VoiceName = p.voiceName
	r.readText(p, &out)

	f, err := r.opt.Fit.Check(p.spec, p.choice.Variant, p.choice.Voice, r.slot.memory())
	if err != nil {
		return out, err
	}
	if f.Level == fit.Blocked {
		return stopped(core.TroubleMemory, core.Userf(nil, "%s", f.Message))
	}
	if f.Level == fit.Busy { // this can change before its turn comes
		out.Notes = append(out.Notes, f.Message)
	}
	if out.MissingBytes, err = r.missingBytes(ctx, p); err != nil {
		return out, err
	}
	if out.MissingBytes > 0 {
		return stopped(core.TroubleDownload, core.Userf(nil, "%s still have to be downloaded.", core.Size(out.MissingBytes)))
	}
	if len(p.sections) == 0 {
		return stopped(core.TroubleText, nothingToRead())
	}
	return out, nil
}

// readText fills in what depends on the text.
func (r *Runner) readText(p *plan, out *core.Outlook) {
	sections, issues := text.Review(p.req.Text, textOptions(p.spec, p.req, p.settings))
	p.sections = sections
	if len(sections) == 0 {
		return
	}
	out.Sent = text.Preview(sections)
	for _, is := range issues {
		if is.OfModel {
			out.Notes = append(out.Notes, is.Message)
		}
	}
	out.AudioSecs = estimate(p.spec, p.req, sections)
	loaded, _ := r.Loaded()
	out.SpentSecs, out.Measured = r.opt.Fit.Estimate(p.spec, p.choice, out.AudioSecs, loaded != p.spec.ID)
}
