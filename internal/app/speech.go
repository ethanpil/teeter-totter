package app

import (
	"context"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// SynthService checks texts and makes clips.
type SynthService struct{ a *App }

// Check looks at a text while it is being typed.
func (s *SynthService) Check(r core.SynthRequest) (core.CheckResult, error) {
	return s.a.runner.Check(r)
}

// Generate queues one clip and returns the job id.
func (s *SynthService) Generate(r core.SynthRequest) (string, error) { return s.a.runner.Generate(r) }

// Outlook tells whether a clip can be made, and if not, what is in the way.
func (s *SynthService) Outlook(ctx context.Context, r core.SynthRequest) (core.Outlook, error) {
	return s.a.runner.Outlook(ctx, r)
}

// Compare queues one clip for each choice and returns the id of the comparison.
// group is "" for a new one. A choice that cannot be made reports it with "job"
// and does not keep the others from being made.
func (s *SynthService) Compare(group string, choices []core.CompareChoice) (string, error) {
	return s.a.runner.Compare(group, choices)
}

// Cancel stops a job, or all jobs of a comparison. Finished parts are kept as a
// shorter clip.
func (s *SynthService) Cancel(job string) error {
	s.a.runner.Cancel(job)
	return nil
}

// Redo makes one section of a clip again with a new seed (or its old one).
func (s *SynthService) Redo(clip string, section int, newSeed bool) (string, error) {
	return s.a.runner.Redo(clip, section, newSeed)
}

// Unload frees the memory of the loaded model.
func (s *SynthService) Unload() error {
	return s.a.runner.Unloaded(s.a.ctx, func(context.Context) error { return nil })
}

// PauseLive pauses or continues the sound of the clip being made.
func (s *SynthService) PauseLive(paused bool) error {
	s.a.runner.PauseLive(paused)
	return nil
}

// StopLive ends the live sound; the clip is still made.
func (s *SynthService) StopLive() error {
	s.a.runner.StopLive()
	return nil
}

// SetVolume takes 0 to 1.
func (s *SynthService) SetVolume(v float64) error {
	s.a.runner.SetVolume(v)
	return nil
}
