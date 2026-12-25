package synth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
)

// Measure is the built-in speed and memory test: it loads the model afresh and
// lets it read a fixed text with its standard settings. The result is kept for
// the fit check and for time estimates.
func (r *Runner) Measure(ctx context.Context, model string, c core.Choice) (core.Measurement, error) {
	spec, err := r.opt.Catalog.Model(model)
	if err != nil {
		return core.Measurement{}, err
	}
	p, err := r.newPlan(r.testRequest(ctx, spec, c))
	if err != nil {
		return core.Measurement{}, err
	}
	if err := r.checkFiles(ctx, p); err != nil {
		return core.Measurement{}, err
	}
	var out core.Measurement
	err = r.Unloaded(ctx, func(ctx context.Context) error {
		var err error
		out, err = r.measure(ctx, p)
		return err
	})
	if err != nil {
		return core.Measurement{}, forPeople(err)
	}
	if err := r.opt.Fit.Record(spec, c, out); err != nil {
		return core.Measurement{}, err
	}
	r.opt.ModelChanged(spec.ID)
	return out, nil
}

// forPeople gives an error that does not end up in a job a plain message.
func forPeople(err error) error {
	var known *core.UserError
	if errors.Is(err, core.ErrCancelled) || errors.As(err, &known) {
		return err
	}
	return core.Userf(err, "%s", messageFor(err))
}

func (r *Runner) testRequest(ctx context.Context, spec *core.ModelSpec, c core.Choice) core.SynthRequest {
	if c.Cloning {
		c.Voice = r.anyVoice(ctx, spec, c)
	}
	req := core.SynthRequest{
		Model: spec.ID, Variant: c.Variant, Language: c.Language, Voice: c.Voice,
		Text: testText(c.Language), Seed: 1,
	}
	if spec.Capabilities.VoiceDesign {
		req.Instruction = "A calm, friendly voice of middle age."
	}
	return req
}

// anyVoice stands in for a cloned voice, which takes as long to speak as one of
// the model's own. It prefers one that is downloaded.
func (r *Runner) anyVoice(ctx context.Context, spec *core.ModelSpec, c core.Choice) string {
	first := ""
	for _, v := range spec.Voices {
		if !v.Speaks(c.Language) {
			continue
		}
		missing, err := r.opt.Catalog.Missing(ctx, spec.ID, core.Choice{Variant: c.Variant, Language: c.Language, Voice: v.ID})
		if err == nil && len(missing) == 0 {
			return v.ID
		}
		if first == "" {
			first = v.ID
		}
	}
	return first
}

func (r *Runner) measure(ctx context.Context, p *plan) (core.Measurement, error) {
	meter, err := sysinfo.WatchPeak()
	if err != nil {
		return core.Measurement{}, err
	}
	defer meter.Stop()
	engine, loadSecs, _, err := r.load(ctx, p)
	if err != nil {
		return core.Measurement{}, err
	}
	out := core.Measurement{LoadSecs: loadSecs, When: time.Now().UnixMilli()}
	rate := float64(engine.SampleRate(p.choice.Voice))
	samples, work := 0, 0.0
	for _, s := range p.sections {
		began := time.Now()
		tr, err := r.slot.speak(ctx, p.input(s, p.req.Seed), func(pcm []float32) error {
			if samples == 0 && len(pcm) > 0 {
				out.FirstSound = time.Since(began).Seconds()
			}
			samples += len(pcm)
			return ctx.Err()
		})
		if err != nil {
			return core.Measurement{}, err
		}
		work += workSecs(began, tr)
	}
	if samples == 0 {
		return core.Measurement{}, core.Userf(nil, "The model made no sound, so its speed is unknown.")
	}
	out.RTF = work / (float64(samples) / rate)
	out.PeakMemory = max(0, int64(meter.Stop())-int64(meter.Start))
	return out, nil
}

// testText returns the text for a language, or the English one.
func testText(language string) string {
	base, _, _ := strings.Cut(language, "-")
	if t, ok := testTexts[base]; ok {
		return t
	}
	return testTexts["en"]
}
