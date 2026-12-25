package voices

import (
	"log/slog"
	"sync"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

const (
	// RecordRate is what most microphones deliver.
	RecordRate = 48000
	// RecordLimit is twice of what any model listens to.
	RecordLimit = 60 * time.Second

	reportEvery = 100 * time.Millisecond
	tooLoud     = 0.99 // of full scale
)

// Recorder is a microphone that is on; *sound.Recorder is one.
type Recorder interface {
	State() sound.RecorderState
	Stop() (sound.Clip, error)
}

// Booth records one take at a time. It is safe for concurrent use.
type Booth struct {
	shelf  *Shelf
	open   func(microphone string) (Recorder, error)
	notify func(core.RecordingUpdate) // must not block

	mu  sync.Mutex
	now *session // nil once its result was handed out
}

// session is one recording. Its result is there when ended is closed.
type session struct {
	language string // of the text that is read aloud

	quit  chan bool // whether to keep the recording
	ended chan struct{}
	take  core.Take
	err   error
}

// NewBooth connects a microphone and a shelf for its recordings. open gets the
// id of a microphone, or "" for the one the system uses.
// notify is told of the end after the microphone was switched off.
func NewBooth(shelf *Shelf, open func(microphone string) (Recorder, error), notify func(core.RecordingUpdate)) *Booth {
	return &Booth{shelf: shelf, open: open, notify: notify}
}

// Start switches the microphone on. language is the one of the text that will be
// read aloud, for the take. After RecordLimit, or when the microphone
// goes away, the recording ends by itself and is kept as a take.
func (b *Booth) Start(microphone, language string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.now != nil && !b.now.over() {
		return core.Userf(nil, "A recording is already running. Stop it first.")
	}
	rec, err := b.open(microphone)
	if err != nil {
		return err
	}
	b.now = &session{language: language, quit: make(chan bool, 1), ended: make(chan struct{})}
	go b.run(b.now, rec)
	return nil
}

func (s *session) over() bool {
	select {
	case <-s.ended:
		return true
	default:
		return false
	}
}

func (b *Booth) run(s *session, rec Recorder) {
	defer close(s.ended)
	last, keep := b.follow(s, rec)
	clip, err := rec.Stop()
	last.Active, last.Level, last.Loud = false, 0, false
	if err != nil {
		last.Message = "" // nothing is kept, and the error says why
	}
	b.notify(last)
	switch {
	case !keep:
	case err != nil:
		s.err = err
	default:
		s.take, s.err = b.shelf.AddRecorded(clip, s.language)
	}
	if s.err != nil { // there may be nobody left to tell
		slog.Warn("recording not kept", "error", s.err)
	}
}

// follow reports the recording until it ends.
func (b *Booth) follow(s *session, rec Recorder) (last core.RecordingUpdate, keep bool) {
	tick := time.NewTicker(reportEvery)
	defer tick.Stop()
	for {
		st := rec.State()
		u := core.RecordingUpdate{Active: true, Seconds: st.Length.Seconds(), Level: min(st.Level, 1), Loud: st.Level >= tooLoud}
		switch {
		case st.Lost:
			u.Message = "The microphone was disconnected. What was recorded before is kept."
			return u, true
		case st.Full:
			u.Message = "The recording stopped after 60 seconds, which is more than enough."
			return u, true
		}
		b.notify(u)
		select {
		case keep := <-s.quit:
			return u, keep
		case <-tick.C:
		}
	}
}

// end stops the present recording and waits for its result, which it hands out
// once. It returns nil when there is none.
func (b *Booth) end(keep bool) *session {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.now
	if s == nil {
		return nil
	}
	s.quit <- keep // has room: nobody else sends, and only once
	<-s.ended
	b.now = nil
	return s
}

// Stop ends the recording and returns it. When it had ended by itself, it
// returns what was kept then.
func (b *Booth) Stop() (core.Take, error) {
	s := b.end(true)
	if s == nil {
		return core.Take{}, core.Userf(nil, "Nothing is being recorded.")
	}
	return s.take, s.err
}

// Cancel ends the recording and forgets it.
func (b *Booth) Cancel() error {
	s := b.end(false)
	if s == nil || s.take.ID == "" {
		return nil
	}
	return b.shelf.Discard(s.take.ID) // it had ended by itself
}

// Leave ends the recording because nobody is there to stop it any more, and
// keeps it as a take. It reports whether there is a new one.
func (b *Booth) Leave() bool {
	s := b.end(true)
	return s != nil && s.take.ID != ""
}
