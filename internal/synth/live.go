package synth

import (
	"log/slog"
	"sync"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

// Player plays sound that is still growing; *sound.Player is one.
type Player interface {
	Append(pcm []float32)
	Finish()
	Play() error
	Pause() error
	SetVolume(v float64)
	State() sound.PlayerState
	Close()
}

const liveTick = 40 * time.Millisecond

// live plays a clip while it is being made. The model never waits for it: its
// own goroutine opens and feeds the speakers. When the model is slower than the
// sound, playing starts late enough not to be interrupted.
//
// All methods may be called on a nil *live, which stands for no live sound.
type live struct {
	rate  int
	delay func(buffered float64) float64 // see startDelay
	quit  chan struct{}
	ended chan struct{}

	mu       sync.Mutex
	queue    []float32 // not yet handed to the player
	finished bool      // nothing more will be added
	stopped  bool
	held     bool // paused by the user
	volume   float64
	problem  string // why nothing is heard
	state    sound.PlayerState
	running  bool    // the player is playing
	wait     float64 // seconds until it starts by itself
}

func newLive(open func() (Player, error), rate int, volume float64, delay func(buffered float64) float64) *live {
	l := &live{rate: rate, volume: volume, delay: delay, quit: make(chan struct{}), ended: make(chan struct{})}
	go l.run(open)
	return l
}

func (l *live) run(open func() (Player, error)) {
	defer close(l.ended)
	player, err := open()
	if err != nil {
		l.fail(err)
		return
	}
	defer player.Close()
	tick := time.NewTicker(liveTick)
	defer tick.Stop()
	for {
		more, err := l.step(player)
		if err != nil {
			l.fail(err)
			return
		}
		if !more {
			l.stop()
			return
		}
		select {
		case <-l.quit:
			return
		case <-tick.C:
		}
	}
}

// step hands over new sound and starts or pauses the player. more is false when
// everything has been heard.
func (l *live) step(player Player) (more bool, err error) {
	l.mu.Lock()
	pcm, finished, held, running := l.queue, l.finished, l.held, l.running
	l.queue = nil
	player.SetVolume(l.volume)
	l.mu.Unlock()

	if len(pcm) > 0 {
		player.Append(pcm)
	}
	if finished {
		player.Finish()
	}
	st := player.State()
	if st.Lost {
		return false, core.Userf(nil, "The speakers or headphones were disconnected.")
	}
	if running && !st.Playing { // it stops by itself only at the end
		return false, nil
	}
	buffered := (st.Duration - st.Position).Seconds()
	if finished && !running && buffered <= 0 { // Play would begin again
		return false, nil
	}
	wait := 0.0
	if !finished {
		wait = l.delay(buffered)
	}
	play := running
	switch {
	case held:
		play = false
	case !running:
		play = wait <= 0 && buffered > 0
	case st.Waiting && !finished:
		play = false // collect enough for the rest instead of stuttering
	}
	if play && !running {
		err = player.Play()
	} else if running && !play {
		err = player.Pause()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.state, l.running, l.wait = st, play, wait
	return true, err
}

func (l *live) fail(err error) {
	slog.Warn("live playback stopped", "error", err)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.problem = messageFor(err)
	l.end()
}

// end is called with the lock held.
func (l *live) end() {
	if !l.stopped {
		l.stopped, l.running, l.queue = true, false, nil
		close(l.quit)
	}
}

// add takes a copy of new sound.
func (l *live) add(pcm []float32) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.stopped {
		l.queue = append(l.queue, pcm...)
	}
}

func (l *live) silence(seconds float64) {
	if l != nil && seconds > 0 {
		l.add(make([]float32, samplesIn(seconds, l.rate)))
	}
}

// finish says that nothing more will be added; the rest is still played.
func (l *live) finish() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.finished = true
}

func (l *live) pause(paused bool) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.held = paused
}

func (l *live) stop() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.end()
}

// closed waits until the speakers are free.
func (l *live) closed() {
	if l != nil {
		<-l.ended
	}
}

func (l *live) setVolume(v float64) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.volume = v
}

func (l *live) level() (seconds, peak float64, on bool) {
	if l == nil {
		return 0, 0, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state.Position.Seconds(), l.state.Level, l.running
}

// status tells what a person should know: a problem, or the seconds until the
// sound starts.
func (l *live) status() (problem string, wait float64) {
	if l == nil {
		return "", 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running || l.held || l.stopped {
		return l.problem, 0
	}
	return "", l.wait
}
