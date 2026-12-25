package synth

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/fit"
	"github.com/ethanpil/teeter-totter/internal/lame"
	"github.com/ethanpil/teeter-totter/internal/library"
	"github.com/ethanpil/teeter-totter/internal/ort"
	"github.com/ethanpil/teeter-totter/internal/store"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
	"github.com/ethanpil/teeter-totter/internal/text"
	"github.com/ethanpil/teeter-totter/internal/voices"
)

// diskSpare is left alone when checking for space.
const diskSpare = 100 << 20

// Generate checks a request and queues it. The returned job id is also the id
// of the clip.
func (r *Runner) Generate(req core.SynthRequest) (string, error) {
	p, err := r.clipPlan(req)
	if err != nil {
		return "", err
	}
	id := library.NewID()
	return id, r.queueClip(id, p)
}

// clipPlan is a plan for which everything is there that a clip needs.
func (r *Runner) clipPlan(req core.SynthRequest) (*plan, error) {
	if voices.IsTake(req.Clone) { // the clip could not be made again later
		return nil, core.Userf(nil, "Save this recording as a voice first.")
	}
	p, err := r.newPlan(req)
	if err != nil {
		return nil, err
	}
	return p, r.checkFiles(r.ctx, p)
}

func (r *Runner) queueClip(id string, p *plan) error {
	return r.queueJob(id, false, p, func(ctx context.Context, pr *progress) (*core.Clip, *core.JobTrace, error) {
		return r.make(ctx, id, p, pr)
	})
}

type jobFunc func(ctx context.Context, pr *progress) (*core.Clip, *core.JobTrace, error)

func (r *Runner) queueJob(id string, redo bool, p *plan, work jobFunc) error {
	pr := newProgress(r.opt.Notify, core.JobUpdate{
		ID: id, Group: p.group, Place: p.place, Model: p.spec.ID, Redo: redo, State: core.JobQueued, Sections: len(p.sections),
	})
	pr.send()
	_, err := r.enqueue(id, p.group, func(ctx context.Context) {
		var clip *core.Clip
		var trace *core.JobTrace
		stop := pr.report()
		err := guard(func() (err error) {
			if ctx.Err() != nil {
				return core.ErrCancelled
			}
			clip, trace, err = work(ctx, pr)
			return orCancelled(ctx, err)
		})
		stop()
		pr.finish(clip, trace, err)
	})
	return err
}

// recording is a clip in the making.
type recording struct {
	r     *Runner
	p     *plan
	pr    *progress
	live  *live
	rate  int
	trace core.JobTrace
}

// open checks the disk, loads the model and starts live playback.
func (r *Runner) open(ctx context.Context, p *plan, pr *progress, needBytes int64, autoplay bool) (*recording, error) {
	if err := r.opt.Library.Ready(); err != nil {
		return nil, err
	}
	if err := r.checkDisk(needBytes); err != nil {
		return nil, err
	}
	return r.begin(ctx, p, pr, autoplay)
}

func (r *Runner) begin(ctx context.Context, p *plan, pr *progress, autoplay bool) (*recording, error) {
	pr.state(core.JobLoading)
	engine, loadSecs, threads, err := r.load(ctx, p)
	if err != nil {
		return nil, err
	}
	rec := &recording{r: r, p: p, pr: pr, rate: engine.SampleRate(p.choice.Voice)}
	rec.trace = core.JobTrace{LoadSecs: loadSecs, Threads: threads, Settings: p.describe(), Sections: []core.SectionTrace{}}
	if autoplay {
		rec.live = r.startLive(rec.rate, pr.delay)
	}
	pr.start(p.sections, p.spec.Capabilities.Streaming, r.guess(p), rec.live)
	return rec, nil
}

// load checks the memory and gets the model.
func (r *Runner) load(ctx context.Context, p *plan) (engine core.Engine, secs float64, threads int, err error) {
	if err := r.findClone(p); err != nil {
		return nil, 0, 0, err
	}
	if err := ort.Settled(ctx); err != nil { // its memory must count as free again
		return nil, 0, 0, err
	}
	o, err := r.loadOptions(p)
	if err != nil {
		return nil, 0, 0, err
	}
	if !r.slot.holds(keyOf(o, p.engine)) {
		f, err := r.opt.Fit.Check(p.spec, p.choice.Variant, p.choice.Voice, r.slot.memory())
		if err != nil {
			return nil, 0, 0, err
		}
		if f.Level == fit.Blocked || f.Level == fit.Busy {
			return nil, 0, 0, core.Userf(nil, "%s", f.Message)
		}
	}
	engine, secs, err = r.slot.load(ctx, o, p.engine)
	return engine, secs, o.Threads, err
}

func (r *Runner) loadOptions(p *plan) (core.LoadOptions, error) {
	m, err := r.opt.Fit.Machine()
	if err != nil {
		return core.LoadOptions{}, err
	}
	// The engine outlives this job, and so must the function that finds files.
	files, err := r.opt.Catalog.Files(r.ctx, p.spec.ID)
	return core.LoadOptions{Spec: p.spec, Choice: p.choice, File: files, Threads: threadsFor(p, m), DataDir: r.opt.DataDir}, err
}

// makeRoom unloads a model that this plan cannot use. Its memory would otherwise
// count as memory that the next one needs.
func (r *Runner) makeRoom(p *plan) error {
	o, err := r.loadOptions(p)
	if err == nil && !r.slot.holds(keyOf(o, p.engine)) {
		r.slot.unload()
	}
	return err
}

// threadsFor is the number that the person chose, or else what suits the computer
// and the model.
func threadsFor(p *plan, m core.Machine) int {
	switch {
	case p.settings.Threads > 0:
		return p.settings.Threads
	case p.spec.Threads > 0:
		return min(p.spec.Threads, m.DefaultThreads)
	}
	return m.DefaultThreads
}

func (r *Runner) checkDisk(need int64) error {
	dir := r.opt.Library.Dir()
	free, err := r.opt.FreeDisk(dir)
	if err != nil {
		return store.SaveError(err, "the clip", dir)
	}
	if need += diskSpare; uint64(need) > free {
		return core.Userf(nil, "This clip needs about %s, but only %s is free on the drive with the history folder. Free some space, or choose another folder in Settings.", core.Size(need), core.Size(int64(free)))
	}
	return nil
}

// guess is what is known about the speed before the first section.
func (r *Runner) guess(p *plan) pace {
	chars := 0
	for _, s := range p.sections {
		chars += s.Characters
	}
	speech := p.speechSecs()
	out := pace{soundGuess: speech / float64(max(chars, 1))}
	if work, _ := r.opt.Fit.Estimate(p.spec, p.choice, speech, false); work > 0 {
		out.workGuess = work / float64(max(chars, 1))
	}
	return out
}

// speechSecs is the expected length without the pauses between sections.
func (p *plan) speechSecs() float64 {
	total := estimate(p.spec, p.req, p.sections)
	for _, s := range p.sections {
		total -= s.PauseBefore + s.PauseAfter
	}
	return total
}

func (rec *recording) speak(ctx context.Context, s text.Section, seed int64) (pcm []float32, err error) {
	began := time.Now()
	trim := newTrimmer(rec.rate, rec.p.settings.KeepSilence, func(chunk []float32) {
		pcm = append(pcm, chunk...)
		rec.live.add(chunk)
	})
	rec.pr.beginSection()
	tr, err := rec.r.slot.speak(ctx, rec.p.input(s, seed), func(chunk []float32) error {
		if len(chunk) > 0 && rec.trace.FirstSound == 0 && len(rec.trace.Sections) == 0 {
			rec.trace.FirstSound = time.Since(began).Seconds()
		}
		rec.pr.sound(float64(len(chunk)) / float64(rec.rate))
		trim.write(chunk)
		return ctx.Err()
	})
	spent := workSecs(began, tr)
	if err != nil {
		if gone := rec.r.findClone(rec.p); gone != nil && ctx.Err() == nil { // deleted in the meantime
			err = errors.Join(gone, err)
		}
		return nil, err
	}
	trim.finish()
	tr.Incomplete = tr.Incomplete || len(pcm) == 0
	secs := float64(len(pcm)) / float64(rec.rate)
	rec.pr.endSection(spent, secs, tr.Incomplete)
	rec.trace.Sections = append(rec.trace.Sections, core.SectionTrace{Trace: tr, Source: s.Source, AudioSecs: secs, SpentSecs: spent})
	return pcm, nil
}

// workSecs is the time that the length of the text accounts for.
func workSecs(began time.Time, tr core.Trace) float64 {
	return max(0, time.Since(began).Seconds()-tr.PrepareSecs)
}

// firstSeed is the seed of the first section; the others count on from it, so
// that one number repeats a whole clip.
func firstSeed(asked int64) int64 {
	if asked >= 0 {
		return asked
	}
	return rand.Int64N(1 << 31)
}

// make produces a new clip. After a failure it returns the finished part along
// with the error.
func (r *Runner) make(ctx context.Context, id string, p *plan, pr *progress) (*core.Clip, *core.JobTrace, error) {
	if err := r.makeRoom(p); err != nil {
		return nil, nil, err
	}
	meter, err := sysinfo.WatchPeak()
	if err != nil {
		return nil, nil, err
	}
	defer meter.Stop()
	rec, err := r.open(ctx, p, pr, r.sizeOf(p).work, p.req.Autoplay)
	if err != nil {
		return nil, nil, err
	}
	c, err := rec.newClip(id)
	if err != nil {
		rec.live.stop()
		return nil, &rec.trace, err
	}
	err = c.addSections(ctx)
	rec.trace.PeakMemory = int64(meter.Stop())
	if err != nil {
		rec.live.stop()
	}
	rec.live.finish()
	clip, err := c.save(err)
	return clip, &rec.trace, err
}

// newClip is the file being written and what will be known about it.
type newClip struct {
	*recording
	clip core.Clip
	out  *soundFile
	keep bool // the sections, to make one of them again later
}

func (rec *recording) newClip(id string) (*newClip, error) {
	p := rec.p
	dir, err := rec.r.opt.Library.WorkDir(id)
	if err != nil {
		return nil, err
	}
	var out *soundFile
	if err = rec.r.opt.Library.Reserve(id, p.req.Text); err == nil {
		out, err = p.createFile(filepath.Join(dir, "clip."+p.req.Format), rec.rate)
	}
	if err != nil {
		return nil, errors.Join(store.SaveError(err, "the clip", dir), rec.r.opt.Library.Discard(id))
	}
	return &newClip{recording: rec, out: out, keep: p.settings.KeepSections, clip: core.Clip{
		ID: id, ModelName: p.spec.Name, VoiceName: p.voiceName, Group: p.group, Place: p.place, Request: p.req, Sections: []core.Section{},
	}}, nil
}

func (p *plan) createFile(path string, rate int) (*soundFile, error) {
	if p.req.Format == "wav" {
		return createWAV(path, rate)
	}
	return createMP3(path, rate, p.settings.MP3Bitrate, lame.Tags{
		Title: p.name(), Artist: p.voiceName, Album: p.spec.Name,
		Comment: "Made with Teeter Totter\n" + p.describe(),
	})
}

func (p *plan) name() string {
	if p.req.Filename != "" {
		return p.req.Filename
	}
	return text.AutoFilename(p.spec.Name, p.voiceName, p.req.Text)
}

func (c *newClip) addSections(ctx context.Context) error {
	seed := firstSeed(c.p.req.Seed)
	for i, s := range c.p.sections {
		if err := ctx.Err(); err != nil {
			return err
		}
		c.live.silence(s.PauseBefore)
		pcm, err := c.speak(ctx, s, seed+int64(i))
		if err != nil {
			return err
		}
		made := core.Section{Text: s.Source, Seed: seed + int64(i), CanRedo: c.keep, Incomplete: c.trace.Sections[i].Incomplete}
		if err := c.add(s, pcm, made); err != nil {
			return store.SaveError(err, "the clip", c.r.opt.Library.Dir())
		}
		c.note()
		c.live.silence(s.PauseAfter)
	}
	return nil
}

// add appends a part to the clip, with the silence around it.
func (c *newClip) add(s text.Section, pcm []float32, made core.Section) error {
	i := len(c.clip.Sections)
	if c.keep {
		if err := writeWAV(c.r.opt.Library.SectionFile(c.clip.ID, i), c.rate, pcm); err != nil {
			return err
		}
	}
	if err := c.out.silence(s.PauseBefore); err != nil {
		return err
	}
	made.Start = c.out.seconds()
	if err := c.out.write(pcm); err != nil {
		return err
	}
	made.Seconds = c.out.seconds() - made.Start
	c.clip.Sections = append(c.clip.Sections, made)
	return c.out.silence(s.PauseAfter)
}

// save closes the file and puts it into the history. cause is why the work
// ended early, or nil.
func (c *newClip) save(cause error) (*core.Clip, error) {
	made := c.trace.Sections[:len(c.clip.Sections)]
	speech, spent := total(made)
	if cause == nil && speech == 0 {
		cause = core.Userf(nil, "The model made no sound for this text. Check the language and the settings.")
	}
	if store.IsDiskFull(cause) { // the shorter clip matters more than the sections
		c.dropSections()
	}
	closeErr := c.out.close()
	if speech == 0 || closeErr != nil {
		return nil, errors.Join(cause, store.SaveError(closeErr, "the clip", c.r.opt.Library.Dir()), c.discard())
	}
	clip := c.clip
	clip.Partial = cause != nil
	clip.Seconds, clip.SpentSecs, clip.RTF = c.out.seconds(), spent, spent/speech
	clip.PeakMemory, clip.Trace = c.trace.PeakMemory, &c.trace
	added, err := c.r.opt.Library.Add(clip, c.out.path, c.p.name())
	if err != nil {
		return nil, errors.Join(cause, err, c.discard())
	}
	c.r.learn(c.p, made)
	return &added, cause
}

func (c *newClip) discard() error { return c.r.opt.Library.Discard(c.clip.ID) }

func (c *newClip) dropSections() {
	for i := range len(c.clip.Sections) + 1 { // the last one may be unfinished
		if err := os.Remove(c.r.opt.Library.SectionFile(c.clip.ID, i)); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("section not removed", "error", err)
		}
	}
	for i := range c.clip.Sections {
		c.clip.Sections[i].CanRedo = false
	}
}

// total adds up seconds of speech and of work.
func total(sections []core.SectionTrace) (speech, spent float64) {
	for _, s := range sections {
		speech += s.AudioSecs
		spent += s.SpentSecs
	}
	return speech, spent
}

// learn improves later time estimates. Incomplete parts do not count: most of the
// work may have gone into silence, which was trimmed.
func (r *Runner) learn(p *plan, sections []core.SectionTrace) {
	speech, spent := total(slices.DeleteFunc(slices.Clone(sections), func(s core.SectionTrace) bool { return s.Incomplete }))
	if err := r.opt.Fit.Learn(p.spec, p.choice, speech, spent); err != nil {
		slog.Warn("speed not remembered", "error", err)
	}
	r.opt.ModelChanged(p.spec.ID)
}
