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
	p, err := r.newPlan(testRequest(spec, c))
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
		return orCancelled(ctx, err)
	})
	var known *core.UserError
	switch {
	case errors.Is(err, core.ErrCancelled), errors.As(err, &known):
		return core.Measurement{}, err
	case err != nil:
		return core.Measurement{}, core.Userf(err, "%s", messageFor(err))
	}
	if err := r.opt.Fit.Record(spec, c, out); err != nil {
		return core.Measurement{}, err
	}
	r.opt.ModelChanged(spec.ID)
	return out, nil
}

func testRequest(spec *core.ModelSpec, c core.Choice) core.SynthRequest {
	req := core.SynthRequest{
		Model: spec.ID, Variant: c.Variant, Language: c.Language, Voice: c.Voice,
		Text: testText(c.Language), Seed: 1,
	}
	if spec.Capabilities.VoiceDesign {
		req.Instruction = "A calm, friendly voice of middle age."
	}
	return req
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
	samples := 0
	began := time.Now()
	for _, s := range p.sections {
		_, err := r.slot.speak(ctx, p.input(s, p.req.Seed), func(pcm []float32) error {
			if samples == 0 && len(pcm) > 0 {
				out.FirstSound = time.Since(began).Seconds()
			}
			samples += len(pcm)
			return ctx.Err()
		})
		if err != nil {
			return core.Measurement{}, err
		}
	}
	if samples == 0 {
		return core.Measurement{}, core.Userf(nil, "The model made no sound, so its speed is unknown.")
	}
	out.RTF = time.Since(began).Seconds() / (float64(samples) / rate)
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
