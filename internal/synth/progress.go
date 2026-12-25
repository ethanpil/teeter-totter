package synth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/text"
)

// reportEvery keeps the screen moving without flooding it.
const reportEvery = 200 * time.Millisecond

// progress reports one job to the screen and predicts how long the rest takes.
type progress struct {
	notify func(core.JobUpdate)

	mu       sync.Mutex
	update   core.JobUpdate
	sections []text.Section
	streams  bool // sound arrives while a section is being made
	pace     pace
	began    time.Time // when the present section was started
	making   float64   // seconds of sound of the present section
	live     *live
}

func newProgress(notify func(core.JobUpdate), u core.JobUpdate) *progress {
	u.RemainSecs = -1
	return &progress{notify: notify, update: u}
}

// report sends updates until the returned function is called.
func (p *progress) report() (stop func()) {
	quit, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		tick := time.NewTicker(reportEvery)
		defer tick.Stop()
		for {
			select {
			case <-quit:
				return
			case <-tick.C:
				p.send()
			}
		}
	}()
	return func() { close(quit); <-ended }
}

func (p *progress) state(s core.JobState) {
	p.mu.Lock()
	p.update.State = s
	p.mu.Unlock()
	p.send()
}

// start announces the sections and what is known about their speed.
func (p *progress) start(sections []text.Section, streams bool, guess pace, l *live) {
	p.mu.Lock()
	p.sections, p.streams, p.pace, p.live = sections, streams, guess, l
	p.update.Sections = len(sections)
	p.mu.Unlock()
	p.state(core.JobRunning)
}

func (p *progress) beginSection() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.began, p.making = time.Now(), 0
}

// sound counts sound of the present section as it arrives.
func (p *progress) sound(seconds float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.making += seconds
}

// endSection counts a section. An incomplete one says nothing about the speed of
// the others.
func (p *progress) endSection(work, sound float64, incomplete bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !incomplete {
		p.pace.add(p.sections[p.update.Section].Characters, work, sound)
	}
	p.update.Section++
	p.update.AudioSecs += sound
	p.update.SpentSecs += work
	p.began, p.making = time.Time{}, 0
}

// rest predicts the parts that are still to be made. It is called with the
// lock held; known is false while there are no figures at all.
func (p *progress) rest() (parts []part, known bool) {
	for i := p.update.Section; i < len(p.sections); i++ {
		s := p.sections[i]
		work, ok := p.pace.workFor(s.Characters)
		if !ok {
			return nil, false
		}
		next := part{work, p.pace.soundFor(s.Characters)}
		if i == p.update.Section && !p.began.IsZero() {
			next.work = max(work-time.Since(p.began).Seconds(), overdue*work)
			next.sound = max(next.sound-p.making, 0)
		}
		next.sound += s.PauseAfter
		if p.streams {
			parts = append(parts, streamed(next)...)
		} else {
			parts = append(parts, next)
		}
	}
	return parts, true
}

// delay tells live playback how long to wait before it starts.
func (p *progress) delay(buffered float64) float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	parts, known := p.rest()
	if !known {
		return 1 // unknown; look again after the first section
	}
	return startDelay(buffered, parts)
}

func (p *progress) send() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.update.State == core.JobRunning {
		p.predict()
	}
	p.notify(p.update) // under the lock, so that updates stay in order
}

func (p *progress) predict() {
	u := &p.update
	parts, known := p.rest()
	u.RemainSecs = -1
	if known {
		u.RemainSecs = 0
		for _, next := range parts {
			u.RemainSecs += next.work
		}
	}
	u.Percent = p.percent()
	u.Message = p.message()
}

func (p *progress) percent() float64 {
	done, all := 0.0, 0.0
	for i, s := range p.sections {
		chars := float64(max(s.Characters, 1))
		all += chars
		if i < p.update.Section {
			done += chars
		}
	}
	if i := p.update.Section; i < len(p.sections) && !p.began.IsZero() {
		if work, known := p.pace.workFor(p.sections[i].Characters); known && work > 0 {
			done += float64(p.sections[i].Characters) * min(0.95, time.Since(p.began).Seconds()/work)
		}
	}
	return 100 * done / all
}

// message is only set when there is something to say beyond the numbers.
func (p *progress) message() string {
	const worthTelling = 3 // seconds
	problem, wait := p.live.status()
	switch {
	case problem != "":
		return p.partName() + " without live sound. " + problem
	case wait >= worthTelling && p.update.Section > 0:
		return fmt.Sprintf("%s. This is slower than speech, so playing starts in about %s.", p.partName(), duration(wait))
	}
	return ""
}

func (p *progress) partName() string {
	if n := len(p.sections); n > 1 {
		return fmt.Sprintf("Making part %d of %d", min(p.update.Section+1, n), n)
	}
	return "Making the clip"
}

func duration(secs float64) string {
	switch {
	case secs < 55:
		return fmt.Sprintf("%d seconds", 5*int(secs/5+1))
	case secs < 90:
		return "a minute"
	}
	return fmt.Sprintf("%.0f minutes", secs/60)
}

// finish sends the last update. clip can be set together with an error: then
// it holds the sections that were finished before.
func (p *progress) finish(clip *core.Clip, trace *core.JobTrace, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	u := &p.update
	u.Clip, u.Trace, u.Message, u.RemainSecs = clip, trace, "", 0
	switch {
	case err == nil:
		u.State, u.Percent = core.JobDone, 100
	case errors.Is(err, core.ErrCancelled):
		u.State = core.JobCancelled
	default:
		slog.Error("clip failed", "model", u.Model, "error", err)
		u.State, u.Error = core.JobFailed, messageFor(err)
		if clip != nil {
			u.Error += " The parts that were finished before are saved in the history."
		}
		if u.Trace == nil {
			u.Trace = &core.JobTrace{Sections: []core.SectionTrace{}}
		}
		u.Trace.ErrorDetail = err.Error()
	}
	p.notify(*u)
}

// messageFor finds the sentence for people in an error.
func messageFor(err error) string {
	var known *core.UserError
	if errors.As(err, &known) {
		return known.Message
	}
	low := strings.ToLower(err.Error())
	for _, sign := range []string{"bad allocation", "bad_alloc", "allocate memory", "out of memory"} {
		if strings.Contains(low, sign) {
			return "This computer ran out of memory. Close some apps, or choose a smaller model or version, and try again."
		}
	}
	return "Something went wrong inside the model. The Debug tab shows the details."
}

// orCancelled replaces whatever a cancelled job ran into: the person asked it
// to stop, so it is not a failure.
func orCancelled(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return core.ErrCancelled
	}
	return err
}
