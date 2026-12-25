package synth

import (
	"log/slog"
	"path/filepath"

	"github.com/ethanpil/teeter-totter/internal/library"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

// Rescue puts the finished parts of clips into the history that were being made
// when the app stopped without warning. It returns how many there were. Call it
// before the first job.
func (r *Runner) Rescue() int {
	lost, err := r.opt.Library.Unfinished(r.opt.Owner)
	if err != nil {
		slog.Warn("unfinished clips not looked for", "error", err)
	}
	saved := 0
	for _, u := range lost {
		found, err := r.rescue(u)
		if err != nil {
			slog.Warn("unfinished clip not saved", "id", u.Clip.ID, "error", err)
		}
		if found && err == nil {
			saved++
		}
	}
	return saved
}

// rescue reports false for a clip without any finished part. It is removed.
func (r *Runner) rescue(u library.Unfinished) (found bool, err error) {
	lib := r.opt.Library
	clip := u.Clip
	speech := 0.0
	for _, s := range clip.Sections {
		speech += s.Seconds
	}
	if speech == 0 {
		return false, lib.Discard(clip.ID)
	}
	dir, err := lib.WorkDir(clip.ID)
	if err != nil {
		return true, err
	}
	path := filepath.Join(dir, u.Sound)
	if filepath.Ext(path) == ".wav" {
		if err := sound.CompleteWAV(path, clip.Seconds); err != nil {
			return true, err
		}
	}
	clip.Partial, clip.RTF = true, clip.SpentSecs/speech
	_, err = lib.Add(clip, path, u.Title)
	return true, err
}

// note writes down how far the clip is. Without it only a sudden end of the app
// loses something, so a failure does not stop the work.
func (c *newClip) note() {
	clip := c.clip
	clip.Seconds = c.out.seconds()
	for _, s := range c.trace.Sections {
		clip.SpentSecs += s.SpentSecs
	}
	err := c.r.opt.Library.Note(library.Unfinished{
		Clip: clip, Title: c.p.name(), Sound: filepath.Base(c.out.path), Owner: c.r.opt.Owner,
	})
	if err != nil {
		slog.Warn("progress of the clip not written down", "error", err)
	}
}
