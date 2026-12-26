// Package download fetches model files: resumable, checked against their
// sha256, and from a second address when the first one fails.
package download

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

const (
	parallel     = 2                      // files at once, all models together
	stallTimeout = 30 * time.Second       // without a single byte, for one try
	quietTime    = 5 * time.Second        // without a single byte, before the screen says so
	reportEvery  = 200 * time.Millisecond // at most five updates a second
	spare        = 100 << 20              // disk space left alone
)

// Item is one file to fetch.
type Item struct {
	Path   string // where it ends up
	Bytes  int64
	SHA256 string
	URLs   []string // best first
}

// Job is everything one choice of a model still needs.
type Job struct {
	Model  string
	Choice core.Choice
	// Items is asked when the job's turn comes, so that files fetched by an
	// earlier job of the same model are not fetched again.
	Items func(ctx context.Context) ([]Item, error)
	// Saved is called for every finished file, right after it was verified.
	Saved func(Item) error
}

// Manager runs jobs: those of one model one after another, different models
// side by side. It is safe for concurrent use.
type Manager struct {
	notify   func(core.DownloadUpdate)
	freeDisk func(folder string) (uint64, error)
	client   *http.Client
	stall    time.Duration
	quiet    time.Duration
	backoff  func(fails int) time.Duration
	slots    chan struct{}

	mu     sync.Mutex
	queues map[string]*queue
	closed bool
}

type queue struct {
	jobs    []Job // the first one is running
	ctx     context.Context
	cancel  context.CancelFunc
	stopped chan struct{}
}

// New returns a manager. notify is called from background goroutines, in order
// for each model, and must not call the manager back directly.
func New(notify func(core.DownloadUpdate), freeDisk func(folder string) (uint64, error)) *Manager {
	return &Manager{
		notify: notify, freeDisk: freeDisk, client: newClient(),
		stall: stallTimeout, quiet: quietTime, backoff: backoff,
		slots: make(chan struct{}, parallel), queues: map[string]*queue{},
	}
}

// Start queues a job without waiting for it. A choice that is already waiting
// or running is not added twice.
func (m *Manager) Start(j Job) error {
	for {
		stopping, err := m.enqueue(j)
		if stopping == nil {
			return err
		}
		<-stopping // the model was just cancelled; its files are being closed
	}
}

func (m *Manager) enqueue(j Job) (stopping <-chan struct{}, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, errors.New("download: closed")
	}
	if q := m.queues[j.Model]; q != nil {
		if q.ctx.Err() != nil {
			return q.stopped, nil
		}
		if !slices.ContainsFunc(q.jobs, func(o Job) bool { return o.Choice == j.Choice }) {
			q.jobs = append(q.jobs, j)
		}
		return nil, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	q := &queue{jobs: []Job{j}, ctx: ctx, cancel: cancel, stopped: make(chan struct{})}
	m.queues[j.Model] = q
	go m.work(j.Model, q)
	return nil, nil
}

func (m *Manager) work(model string, q *queue) {
	defer close(q.stopped)
	defer q.cancel()
	for {
		m.mu.Lock()
		if len(q.jobs) == 0 {
			delete(m.queues, model)
			m.mu.Unlock()
			return
		}
		job := q.jobs[0]
		m.mu.Unlock()

		final := m.run(q.ctx, job)

		// Taken off the list before the result is announced, so that trying the
		// same choice again right away is not mistaken for a duplicate.
		m.mu.Lock()
		q.jobs = q.jobs[1:]
		m.mu.Unlock()
		m.notify(final)
	}
}

// Busy reports whether a model has downloads running or waiting; "" asks about
// all models.
func (m *Manager) Busy(model string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if model == "" {
		return len(m.queues) > 0
	}
	return m.queues[model] != nil
}

// Cancel stops everything queued for a model and waits until no file is open.
// What has arrived is kept for next time.
func (m *Manager) Cancel(model string) {
	m.mu.Lock()
	q := m.queues[model]
	m.mu.Unlock()
	if q != nil {
		q.cancel()
		<-q.stopped
	}
}

// Close stops all downloads; none can be started afterwards.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	var all []*queue
	for _, q := range m.queues {
		q.cancel()
		all = append(all, q)
	}
	m.mu.Unlock()
	for _, q := range all {
		<-q.stopped
	}
}

// run does one job and returns its last update.
func (m *Manager) run(ctx context.Context, j Job) core.DownloadUpdate {
	p := &progress{quiet: m.quiet, update: core.DownloadUpdate{Model: j.Model, Choice: j.Choice, State: "running"}}
	stop := p.report(m.notify)
	err := m.fetchAll(ctx, j, p)
	stop()
	u := p.snapshot()
	u.Rate = 0
	switch {
	case err == nil:
		u.State = "done"
	case ctx.Err() != nil:
		u.State = "cancelled"
	default:
		u.State, u.Error = "failed", friendly(err)
		slog.Warn("download failed", "model", j.Model, "error", err)
	}
	return u
}

func (m *Manager) fetchAll(ctx context.Context, j Job, p *progress) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	items, err := j.Items(ctx)
	if err != nil {
		return err
	}
	if err := m.checkSpace(items); err != nil {
		return err
	}
	for _, it := range items {
		p.total.Add(it.Bytes)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	for _, it := range items {
		if !m.takeSlot(ctx) {
			break
		}
		wg.Go(func() {
			defer func() { <-m.slots }()
			if err := m.fetchOne(ctx, it, j, p); err != nil {
				cancel(err) // the first failure stops the other file
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}

func (m *Manager) takeSlot(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case m.slots <- struct{}{}:
		return true
	}
}

func (m *Manager) fetchOne(ctx context.Context, it Item, j Job, p *progress) error {
	p.begin(it)
	defer p.end(it)
	f := &fetcher{
		client: m.client, stall: m.stall, backoff: m.backoff, item: it,
		done: func(n int64) { p.done.Add(n) }, check: p.setVerifying,
	}
	if err := f.run(ctx); err != nil {
		return err
	}
	return j.Saved(it)
}

// checkSpace refuses a job that would fill the disk.
func (m *Manager) checkSpace(items []Item) error {
	if len(items) == 0 {
		return nil
	}
	var need int64
	for _, it := range items {
		have, err := partSize(it.Path)
		if err != nil {
			return err
		}
		need += max(0, it.Bytes-have)
	}
	folder := filepath.Dir(items[0].Path)
	free, err := m.freeDisk(folder)
	if err != nil {
		return core.Userf(err, "Can't open the Models folder. Check that its drive is connected.")
	}
	if uint64(need+spare) > free {
		return core.Userf(nil, "%s is needed, but only %s is free. Free some space.", core.Size(need+spare), core.Size(int64(free)))
	}
	return nil
}

// friendly picks the sentence shown to people.
func friendly(err error) string {
	var local localError
	if errors.As(err, &local) {
		folder := "the Models folder"
		var pe *os.PathError
		if errors.As(err, &pe) {
			folder = filepath.Dir(pe.Path)
		}
		err = store.SaveError(local.error, folder)
	}
	var u *core.UserError
	if errors.As(err, &u) {
		return u.Message
	}
	return "The download stopped unexpectedly. Try again."
}

// progress collects numbers from several files and reports them at a steady pace.
type progress struct {
	done, total atomic.Int64
	quiet       time.Duration

	mu        sync.Mutex
	active    []Item
	verifying int
	update    core.DownloadUpdate
	speed     speedometer
	seen      int64     // done, when it last changed
	changed   time.Time // when that was, or when a file was begun
}

func (p *progress) begin(it Item) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.active = append(p.active, it)
	p.changed = time.Now()
}

func (p *progress) end(it Item) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.active = slices.DeleteFunc(p.active, func(o Item) bool { return o.Path == it.Path })
}

// file names the largest file being fetched: small ones pass too quickly.
func (p *progress) file() string {
	if len(p.active) == 0 {
		return ""
	}
	largest := slices.MaxFunc(p.active, func(a, b Item) int { return cmp.Compare(a.Bytes, b.Bytes) })
	return filepath.Base(largest.Path)
}

func (p *progress) setVerifying(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if on {
		p.verifying++
		return
	}
	p.verifying--
	p.speed = speedometer{} // data read from disk is not download speed
}

func (p *progress) snapshot() core.DownloadUpdate {
	p.mu.Lock()
	defer p.mu.Unlock()
	u := p.update
	u.Done, u.Total, u.File = p.done.Load(), p.total.Load(), p.file()
	now := time.Now()
	if u.Done != p.seen || p.verifying > 0 {
		p.seen, p.changed = u.Done, now
	}
	if p.verifying > 0 {
		u.State = "verifying"
		return u
	}
	u.Rate = p.speed.add(now, u.Done)
	if len(p.active) > 0 && now.Sub(p.changed) >= p.quiet {
		u.State = "waiting"
	}
	return u
}

// report sends changed figures until the returned function is called.
func (p *progress) report(notify func(core.DownloadUpdate)) (stop func()) {
	quit, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		tick := time.NewTicker(reportEvery)
		defer tick.Stop()
		var last core.DownloadUpdate
		for {
			if u := p.snapshot(); u != last {
				notify(u)
				last = u
			}
			select {
			case <-quit:
				return
			case <-tick.C:
			}
		}
	}()
	return func() { close(quit); <-ended }
}

// speedometer averages over the last few seconds.
type speedometer struct {
	times [25]time.Time
	bytes [25]int64
	n     int
}

func (s *speedometer) add(now time.Time, total int64) float64 {
	size := len(s.times)
	oldest := 0
	if s.n >= size {
		oldest = s.n % size
	}
	first, start := s.times[oldest], s.bytes[oldest]
	s.times[s.n%size], s.bytes[s.n%size] = now, total
	s.n++
	secs := now.Sub(first).Seconds()
	if s.n == 1 || secs < 0.5 || total < start {
		return 0
	}
	return float64(total-start) / secs
}
