package synth

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/library"
	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/store"
	"github.com/ethanpil/teeter-totter/internal/text"
	"github.com/ethanpil/teeter-totter/internal/voices"
)

// Redo makes one section of a clip again and puts it in the place of the old
// one, with the same silence around it. It uses the pronunciation list as it is
// now, so that a word can be corrected.
func (r *Runner) Redo(clipID string, section int, newSeed bool) (string, error) {
	clip, err := r.opt.Library.Get(clipID)
	if err != nil {
		return "", err
	}
	if clip.Missing {
		return "", library.ErrFileGone
	}
	if section < 0 || section >= len(clip.Sections) || slices.ContainsFunc(clip.Sections, func(s core.Section) bool { return !s.CanRedo }) {
		return "", core.Userf(nil, "This clip's parts weren't saved. Generate the clip again.")
	}
	p, err := r.planAgain(clip, section)
	if errors.Is(err, voices.ErrNoVoice) {
		return "", core.Userf(err, "%s was deleted. Generate a new clip with another voice.", clip.VoiceName)
	}
	if err != nil {
		return "", err
	}
	if err := r.checkFiles(r.ctx, p); err != nil {
		return "", err
	}
	seed := clip.Sections[section].Seed
	if newSeed {
		seed = firstSeed(-1)
	}
	id := library.NewID()
	return id, r.queueJob(id, true, p, func(ctx context.Context, pr *progress) (*core.Clip, *core.JobTrace, error) {
		made, trace, err := r.remake(ctx, clipID, section, seed, p, pr)
		if err != nil {
			if _, gone := r.opt.Library.Get(clipID); errors.Is(gone, library.ErrNoClip) { // deleted in the meantime
				return nil, trace, core.ErrCancelled
			}
		}
		return made, trace, err
	})
}

// planAgain plans one section of a clip. The whole text is planned, because the
// words around a section decide how it begins and ends, and because the parts of a
// very long word have the same source.
func (r *Runner) planAgain(clip core.Clip, section int) (*plan, error) {
	req := clip.Request
	req.Filename = strings.TrimSuffix(clip.Name, filepath.Ext(clip.Name)) // the title inside the file
	p, err := r.newPlan(req)
	if err != nil {
		return nil, err
	}
	source := clip.Sections[section].Text
	same := 0 // sections before this one with the same source
	for _, s := range clip.Sections[:section] {
		if s.Text == source {
			same++
		}
	}
	for _, s := range p.sections {
		if s.Source != source {
			continue
		}
		if same == 0 {
			p.sections = []text.Section{s}
			return p, nil
		}
		same--
	}
	// The text is divided differently now, for example because the pronunciation
	// list has changed.
	req.Text = source
	return r.newPlan(req)
}

// remake speaks the section and builds the file again from the kept sections.
// The old clip stays as it is until the new one is complete.
func (r *Runner) remake(ctx context.Context, clipID string, section int, seed int64, p *plan, pr *progress) (*core.Clip, *core.JobTrace, error) {
	old, err := r.opt.Library.Get(clipID) // again: a job before this one may have changed it
	if err != nil {
		return nil, nil, err
	}
	rec, err := r.open(ctx, p, pr, old.Bytes+r.sizeOf(p).work, p.settings.Autoplay)
	if err != nil {
		return nil, nil, err
	}
	pcm, err := rec.speakAll(ctx, seed)
	if err == nil && len(pcm) == 0 {
		err = core.Userf(nil, "The model returned no sound. Try again.")
	}
	if err != nil {
		rec.live.stop()
		return nil, &rec.trace, err
	}
	rec.live.finish()
	clip, err := rec.replace(ctx, &old, section, seed, pcm)
	if err != nil {
		return nil, &rec.trace, store.SaveError(err, r.opt.Library.Dir())
	}
	return clip, &rec.trace, nil
}

// speakAll returns all sections of the plan as one. For a part that is made
// again there is more than one only when its text is split differently now.
func (rec *recording) speakAll(ctx context.Context, seed int64) ([]float32, error) {
	var all []float32
	for i, s := range rec.p.sections {
		pcm, err := rec.speak(ctx, s, seed+int64(i))
		if err != nil {
			return nil, err
		}
		all = append(all, pcm...)
		if i < len(rec.p.sections)-1 {
			all = append(all, make([]float32, samplesIn(s.PauseAfter, rec.rate))...)
			rec.live.silence(s.PauseAfter)
		}
	}
	return all, nil
}

func (rec *recording) replace(ctx context.Context, old *core.Clip, section int, seed int64, pcm []float32) (*core.Clip, error) {
	lib := rec.r.opt.Library
	files := make([]string, len(old.Sections))
	for i := range files {
		files[i] = lib.SectionFile(old.ID, i)
	}
	rate, err := wavRate(files[section])
	if err != nil {
		return nil, unreadable(err, section)
	}
	dir := filepath.Dir(files[section]) // not WorkDir, which would bring back a deleted clip's folder
	kept, fresh := files[section], filepath.Join(dir, "redo.wav")
	files[section] = fresh
	target := filepath.Join(dir, "joined."+rec.p.req.Format)
	defer removeAll(fresh, target)
	if err := writeWAV(fresh, rate, sound.Resample(pcm, rec.rate, rate)); err != nil {
		return nil, err
	}
	if rec.trace.Unchanged, err = sameContent(fresh, kept); err != nil {
		return nil, err
	}
	next := *old
	next.Sections = slices.Clone(old.Sections)
	next.Sections[section].Seed = seed
	next.Sections[section].Incomplete = slices.ContainsFunc(rec.trace.Sections, func(s core.SectionTrace) bool { return s.Incomplete })
	if err := rec.join(ctx, target, rate, files, &next); err != nil {
		return nil, err
	}
	next.Trace = replaceTrace(old.Trace, section, rec.trace.Sections)
	saved, err := lib.Update(next, target)
	if err != nil {
		return nil, err
	}
	// The clip is complete. If this fails, only a later repair would bring the
	// old sound of this section back.
	if err := store.Rename(fresh, kept); err != nil {
		slog.Warn("new section not kept", "error", err)
	}
	return &saved, nil
}

// join writes all sections with the silence they had between them, and notes
// where each one begins now.
func (rec *recording) join(ctx context.Context, path string, rate int, files []string, clip *core.Clip) error {
	gaps := silences(clip)
	out, err := rec.p.createFile(path, rate)
	if err != nil {
		return err
	}
	err = out.silence(gaps[0])
	for i := 0; err == nil && i < len(files); i++ {
		if err = ctx.Err(); err != nil {
			break
		}
		start := out.seconds()
		err = out.appendWAV(files[i])
		if damaged := (readError{}); errors.As(err, &damaged) {
			err = unreadable(damaged, i)
		}
		clip.Sections[i].Start, clip.Sections[i].Seconds = start, out.seconds()-start
		if err == nil {
			err = out.silence(gaps[i+1])
		}
	}
	clip.Seconds = out.seconds()
	return errors.Join(err, out.close())
}

func unreadable(cause error, section int) error {
	return core.Userf(cause, "Part %d is damaged or missing. Generate the clip again.", section+1)
}

// silences returns the seconds before the first section and after each one.
func silences(c *core.Clip) []float64 {
	out := []float64{c.Sections[0].Start}
	for i, s := range c.Sections {
		next := c.Seconds
		if i+1 < len(c.Sections) {
			next = c.Sections[i+1].Start
		}
		out = append(out, max(0, next-s.Start-s.Seconds))
	}
	return out
}

func wavRate(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	r, err := sound.NewWAVReader(f)
	if err != nil {
		return 0, err
	}
	return r.SampleRate, nil
}

func sameContent(a, b string) (bool, error) {
	one, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	other, err := os.ReadFile(b)
	return bytes.Equal(one, other), err
}

// removeAll removes files that the next redo would write over anyway.
func removeAll(paths ...string) {
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("working file not removed", "error", err)
		}
	}
}

// replaceTrace returns a copy of the clip's trace with the new section in it.
func replaceTrace(old *core.JobTrace, section int, made []core.SectionTrace) *core.JobTrace {
	if old == nil || section >= len(old.Sections) || len(made) == 0 {
		return old
	}
	merged := made[0]
	for _, m := range made[1:] {
		merged.Sent = strings.TrimSpace(merged.Sent + "\n" + m.Sent)
		merged.Phonemes = strings.TrimSpace(merged.Phonemes + "\n" + m.Phonemes)
		merged.Notes = append(slices.Clip(merged.Notes), m.Notes...)
		merged.Tokens += m.Tokens
		merged.AudioSecs += m.AudioSecs
		merged.SpentSecs += m.SpentSecs
		merged.PrepareSecs += m.PrepareSecs
		merged.Incomplete = merged.Incomplete || m.Incomplete
	}
	merged.Source = old.Sections[section].Source
	next := *old
	next.Sections = slices.Clone(old.Sections)
	next.Sections[section] = merged
	return &next
}
