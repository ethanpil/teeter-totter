package synth

import (
	"context"
	"path/filepath"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

// maxPreview is a few sentences. Longer texts belong in a clip, which can be
// followed and keeps what is finished.
const maxPreview = 500

// Preview speaks a short text into a WAV file, without a trace in the history.
// It waits until the clips before it are made.
func (r *Runner) Preview(ctx context.Context, req core.SynthRequest, path string) error {
	if utf8.RuneCountInString(req.Text) > maxPreview {
		return core.Userf(nil, "This text is too long for a preview. Use %d characters at most.", maxPreview)
	}
	p, err := r.newPlan(req)
	if err != nil {
		return err
	}
	if err := r.checkFiles(ctx, p); err != nil {
		return err
	}
	err = r.await(ctx, func(ctx context.Context) error { return r.preview(ctx, p, path) })
	if err != nil {
		return forPeople(err)
	}
	return nil
}

func (r *Runner) preview(ctx context.Context, p *plan, path string) error {
	unseen := newProgress(func(core.JobUpdate) {}, core.JobUpdate{})
	rec, err := r.begin(ctx, p, unseen, false)
	if err != nil {
		return err
	}
	pcm, err := rec.speakAll(ctx, firstSeed(p.req.Seed))
	if err != nil {
		return err
	}
	if len(pcm) == 0 {
		return core.Userf(nil, "The model made no sound for this text. Check the language and the settings.")
	}
	return store.SaveError(writeWAV(path, rec.rate, pcm), "the preview", filepath.Dir(path))
}
