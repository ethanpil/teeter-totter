// Package synth makes clips. It keeps a queue of jobs and one loaded model,
// speaks a text section by section, plays the sound while it is being made and
// saves the result in the history.
package synth

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/ethanpil/teeter-totter/internal/catalog"
	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/fit"
	"github.com/ethanpil/teeter-totter/internal/library"
	"github.com/ethanpil/teeter-totter/internal/ort"
)

// idleUnload is how long a model stays in memory without being used.
const idleUnload = 10 * time.Minute

// Options connects a Runner to the rest of the app.
type Options struct {
	Catalog  *catalog.Catalog
	Library  *library.Library
	Fit      *fit.Checker
	Settings func() core.Settings
	FreeDisk func(folder string) (uint64, error)
	// Prepare is called before a model is loaded, to start the native
	// libraries. It is called often and must be quick when nothing is left to do.
	Prepare func() error
	DataDir string // the folder that holds espeak-ng-data
	Owner   string // names this copy of the app in the notes about unfinished clips
	// Clone finds the recording behind SynthRequest.Clone, and its name.
	Clone func(ref string) (c core.Clone, name string, err error)
	// OpenPlayer opens the speakers for live playback.
	OpenPlayer func(sampleRate int) (Player, error)

	// Both are called from background goroutines and must not block.
	Notify       func(core.JobUpdate)
	ModelChanged func(id string) // loaded, unloaded, or its measured speed changed
}

// Runner makes one clip at a time. It is safe for concurrent use.
type Runner struct {
	opt    Options
	ctx    context.Context
	cancel context.CancelFunc
	slot   *slot
	ended  chan struct{} // the worker has stopped

	mu     sync.Mutex
	wake   *sync.Cond // the queue or closed changed
	queue  []*task
	active *task
	closed bool
	idle   *time.Timer // unloads the model; nil while there is work
	live   *live
	volume float64
}

// task is one entry of the queue. A cancelled task still runs, so that it can
// report its end.
type task struct {
	id     string // job id, or "" for internal work
	group  string // comparison that the job belongs to, or ""
	ctx    context.Context
	cancel context.CancelFunc
	run    func(ctx context.Context)
	done   chan struct{}
}

func (t *task) finish() {
	t.run(t.ctx)
	t.cancel()
	close(t.done)
}

// New starts the worker. Call Close to end it.
func New(o Options) *Runner {
	r := &Runner{opt: o, ended: make(chan struct{}), volume: 1}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	r.wake = sync.NewCond(&r.mu)
	r.slot = &slot{prepare: o.Prepare, changed: o.ModelChanged}
	go r.work()
	return r
}

func (r *Runner) work() {
	defer close(r.ended)
	for {
		t := r.next()
		if t == nil {
			r.slot.unload()
			// The app must not end in the middle of a load.
			if err := ort.Settled(context.Background()); err != nil {
				slog.Error("waiting for a cancelled load", "error", err)
			}
			return
		}
		t.finish()
	}
}

// next waits for work. It returns nil after Close, once the queue is empty.
func (r *Runner) next() *task {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.active = nil
	for len(r.queue) == 0 {
		if r.closed {
			return nil
		}
		if r.idle == nil && r.slot.model() != "" {
			r.idle = time.AfterFunc(idleUnload, r.unloadIdle)
		}
		r.wake.Wait()
	}
	if r.idle != nil {
		r.idle.Stop()
		r.idle = nil
	}
	r.active, r.queue = r.queue[0], r.queue[1:]
	return r.active
}

func (r *Runner) unloadIdle() {
	if _, err := r.enqueue("", "", func(context.Context) { r.slot.unload() }); err != nil {
		slog.Debug("idle model not unloaded", "reason", err)
	}
}

func (r *Runner) enqueue(id, group string, run func(ctx context.Context)) (*task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, core.Userf(nil, "Teeter Totter is closing.")
	}
	t := &task{id: id, group: group, run: run, done: make(chan struct{})}
	t.ctx, t.cancel = context.WithCancel(r.ctx)
	r.queue = append(r.queue, t)
	r.wake.Broadcast()
	return t, nil
}

// Cancel stops a job, or all jobs of a comparison. Sections that are already
// finished are kept as a shorter clip. Cancelling what has ended does nothing.
func (r *Runner) Cancel(id string) {
	if id != "" { // the name of internal work
		r.stop(func(t *task) bool { return t.id == id || t.group == id })
	}
}

// stop ends the tasks that match, whether they wait or run.
func (r *Runner) stop(is func(*task) bool) {
	r.mu.Lock()
	if r.active != nil && is(r.active) {
		r.active.cancel()
		if r.active.id != "" {
			r.live.stop()
		}
	}
	var waiting, rest []*task
	for _, t := range r.queue {
		if is(t) {
			waiting = append(waiting, t)
		} else {
			rest = append(rest, t)
		}
	}
	r.queue = rest
	r.mu.Unlock()
	for _, t := range waiting {
		t.cancel()
		t.finish()
	}
}

// await runs fn when its turn has come, and waits for the end. When ctx ends
// first, fn is stopped, or never started.
func (r *Runner) await(ctx context.Context, fn func(ctx context.Context) error) error {
	var err error
	mine, queueErr := r.enqueue("", "", func(ctx context.Context) {
		if err = ctx.Err(); err == nil {
			err = guard(func() error { return fn(ctx) })
		}
		err = orCancelled(ctx, err)
	})
	if queueErr != nil {
		return queueErr
	}
	defer context.AfterFunc(ctx, func() { r.stop(func(t *task) bool { return t == mine }) })()
	<-mine.done
	return err
}

// Busy reports whether a clip is being made or waiting.
func (r *Runner) Busy() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	isJob := func(t *task) bool { return t.id != "" }
	return r.active != nil && isJob(r.active) || slices.ContainsFunc(r.queue, isJob)
}

// Unloaded frees the model and calls fn while none is loaded, for example to
// delete or move model files. It refuses while a clip is being made.
func (r *Runner) Unloaded(ctx context.Context, fn func(ctx context.Context) error) error {
	if r.Busy() {
		return core.Userf(nil, "A clip is being made. Wait until it is finished, or cancel it, and try again.")
	}
	return r.await(ctx, func(ctx context.Context) error {
		r.slot.unload()
		if err := ort.Settled(ctx); err != nil {
			return err
		}
		return fn(ctx)
	})
}

// Loaded returns the id of the model in memory, or "", and the memory it takes.
func (r *Runner) Loaded() (model string, bytes int64) {
	return r.slot.model(), r.slot.memory()
}

// Close stops all work and waits for it. Finished sections are saved.
func (r *Runner) Close() {
	r.mu.Lock()
	r.closed = true
	if r.idle != nil {
		r.idle.Stop()
	}
	r.cancel()
	r.live.stop()
	r.wake.Broadcast()
	r.mu.Unlock()
	<-r.ended
	r.playing().closed()
}

// ---- live playback ---------------------------------------------------------

// startLive replaces what is playing. It returns nil, no live sound, once the
// runner is closed.
func (r *Runner) startLive(sampleRate int, delay func(buffered float64) float64) *live {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	before := r.live
	before.stop()
	r.live = newLive(func() (Player, error) {
		before.closed() // so that Close needs to wait only for the last one
		return r.opt.OpenPlayer(sampleRate)
	}, sampleRate, r.volume, delay)
	return r.live
}

func (r *Runner) playing() *live {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.live
}

// PauseLive pauses or continues the sound of the clip being made. The work
// goes on.
func (r *Runner) PauseLive(paused bool) { r.playing().pause(paused) }

// StopLive ends the live sound for this clip. The work goes on.
func (r *Runner) StopLive() { r.playing().stop() }

// Silence ends the live sound and waits until the speakers are free. The work
// goes on.
func (r *Runner) Silence() {
	l := r.playing()
	l.stop()
	l.closed()
}

// SetVolume takes 0 to 1 and also applies to later clips.
func (r *Runner) SetVolume(v float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.volume = v
	r.live.setVolume(v)
}

// Level describes the live sound at this moment. on is false when nothing is
// heard.
func (r *Runner) Level() (seconds, peak float64, on bool) { return r.playing().level() }
