//go:build cgo

package sound

import (
	"encoding/binary"
	"math"
	"sync"
	"time"

	"github.com/gen2brain/malgo"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const (
	fadeTime = 10 * time.Millisecond  // for pause, seek and volume, against clicks
	fadeWait = 150 * time.Millisecond // for the device to ask for the samples that fade out
	tailTime = 250 * time.Millisecond // until the device has played what it was given
)

// Player plays mono sound that may still be growing. All methods are safe for
// concurrent use.
type Player struct {
	rate   int
	system *System

	// devMu serialises starting and stopping the device. The sound thread never
	// takes it, because both wait for that thread.
	devMu sync.Mutex
	dev   *malgo.Device // nil once closed

	mu       sync.Mutex
	pcm      []int16 // samples from base on
	base     int     // samples forgotten at the front
	keep     int     // played samples to remember, or -1 for all
	pos      int     // next sample, counted from the start of the clip
	playing  bool
	finished bool // nothing more will be appended
	lost     bool
	starved  bool
	volume   float32
	gain     float32 // moves towards volume, or 0 while paused
	level    float32
	tail     int // samples of silence sent after the end
	done     chan struct{}
	doneOnce sync.Once
}

// PlayerOptions for NewPlayer.
type PlayerOptions struct {
	SampleRate int
	// KeepBehind limits how far back Seek can go, so that a very long text does
	// not stay in memory once it has been heard. 0 keeps everything.
	KeepBehind time.Duration
}

// NewPlayer opens the system's default output, paused, at full volume.
func (s *System) NewPlayer(o PlayerOptions) (*Player, error) {
	p := newPlayer(o)
	dev, err := s.openSpeakers(o.SampleRate, p.fill, p.stopped)
	if err != nil {
		return nil, core.Userf(err, "No speakers or headphones could be used. Connect some and try again.")
	}
	p.system, p.dev = s, dev
	return p, nil
}

func newPlayer(o PlayerOptions) *Player {
	p := &Player{rate: o.SampleRate, keep: -1, volume: 1, done: make(chan struct{})}
	if o.KeepBehind > 0 {
		p.keep = p.samples(o.KeepBehind)
	}
	return p
}

func (p *Player) samples(d time.Duration) int { return int(d.Seconds() * float64(p.rate)) }
func (p *Player) time(samples int) time.Duration {
	return time.Duration(float64(samples) / float64(p.rate) * float64(time.Second))
}
func (p *Player) end() int { return p.base + len(p.pcm) }

// fill gives the device its next samples. It runs on the sound thread, and the
// buffer arrives silent.
func (p *Player) fill(out, _ []byte, _ uint32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.level = 0
	step := float32(1 / (fadeTime.Seconds() * float64(p.rate)))
	i := 0
	for ; i+4 <= len(out) && p.pos < p.end(); i += 4 {
		target := p.volume
		if !p.playing {
			target = 0
		}
		p.gain += max(-step, min(step, target-p.gain))
		if !p.playing && p.gain == 0 {
			return
		}
		v := float32(p.pcm[p.pos-p.base]) / fullScale
		p.pos++
		p.level = max(p.level, v, -v)
		binary.LittleEndian.PutUint32(out[i:], math.Float32bits(v*p.gain))
	}
	silent := (len(out) - i) / 4
	p.starved = silent > 0 && !p.finished
	if silent == 0 || !p.playing {
		return
	}
	p.gain = 0 // fade in when there is sound again
	if p.finished {
		if p.tail += silent; p.tail >= p.samples(tailTime) {
			p.playing = false
			p.doneOnce.Do(func() { close(p.done) })
			go p.rest()
		}
	}
}

// rest stops the device after the end of the clip, unless Play was faster.
func (p *Player) rest() {
	p.devMu.Lock()
	defer p.devMu.Unlock()
	if p.dev != nil && !p.State().Playing {
		p.dev.Stop() // nothing depends on it: the device only plays silence
	}
}

// stopped is called when the device stops, also when it was unplugged.
func (p *Player) stopped() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.playing {
		p.playing, p.lost = false, true
	}
}

// Append adds samples while the model is still working.
func (p *Player) Append(pcm []float32) {
	added := make([]int16, len(pcm)) // before locking, not to hold up the sound thread
	for i, v := range pcm {
		added[i] = ToInt16(v)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.keep >= 0 {
		// Moving the rest is only worth it for a good part of the buffer.
		if old := p.pos - p.keep - p.base; old > p.keep && old > len(p.pcm)/2 {
			p.pcm = p.pcm[:copy(p.pcm, p.pcm[old:])]
			p.base += old
		}
	}
	p.pcm = append(p.pcm, added...)
}

// Finish says that nothing more will be appended.
func (p *Player) Finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.finished = true
}

// Play starts or continues; from the beginning if the clip had ended.
func (p *Player) Play() error {
	p.devMu.Lock()
	defer p.devMu.Unlock()
	if p.dev == nil {
		return core.Userf(nil, "This player is closed.")
	}
	p.begin()
	if p.dev.IsStarted() {
		return nil
	}
	if err := p.dev.Start(); err != nil {
		p.mu.Lock()
		p.playing = false
		p.mu.Unlock()
		return core.Userf(err, "The sound could not be played. Check your speakers or headphones.")
	}
	return nil
}

// begin is Play without the device.
func (p *Player) begin() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.finished && p.pos == p.end() {
		p.pos = p.base
	}
	p.playing, p.lost, p.starved, p.tail = true, false, false, 0
}

// Pause keeps the position.
func (p *Player) Pause() error {
	p.devMu.Lock()
	defer p.devMu.Unlock()
	p.mu.Lock()
	p.playing = false
	p.mu.Unlock()
	if p.dev == nil || !p.dev.IsStarted() {
		return nil
	}
	for end := time.Now().Add(fadeWait); !p.faded() && time.Now().Before(end); {
		time.Sleep(fadeTime / 2)
	}
	return p.dev.Stop()
}

func (p *Player) faded() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.gain == 0
}

// Stop pauses and goes back to the beginning.
func (p *Player) Stop() error {
	err := p.Pause()
	p.Seek(0)
	return err
}

// Seek moves to t, within the sound that is in memory.
func (p *Player) Seek(t time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pos = max(p.base, min(p.end(), p.samples(t)))
	p.gain, p.tail = 0, 0
}

// SetVolume takes 0 to 1.
func (p *Player) SetVolume(v float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.volume = float32(max(0, min(1, v)))
}

// PlayerState is what a player bar shows.
type PlayerState struct {
	Position time.Duration
	Duration time.Duration // of the sound received so far
	Playing  bool
	Waiting  bool    // playing, but the model has not caught up
	Lost     bool    // the output device went away; Play tries again
	Level    float64 // peak of the last 50 ms or so, before volume, 0 to 1
}

// State returns the current state. Poll it 10 to 20 times a second.
func (p *Player) State() PlayerState {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := PlayerState{
		Position: p.time(p.pos),
		Duration: p.time(p.end()),
		Playing:  p.playing,
		Waiting:  p.playing && p.starved,
		Lost:     p.lost,
	}
	if p.playing {
		s.Level = float64(p.level)
	}
	return s
}

// Done is closed when the finished clip has been heard to its end for the first
// time, or when the player is closed.
func (p *Player) Done() <-chan struct{} { return p.done }

// Close stops the sound and frees the device. Closing twice is fine.
func (p *Player) Close() {
	p.devMu.Lock()
	defer p.devMu.Unlock()
	p.mu.Lock()
	p.playing = false
	p.mu.Unlock()
	if p.dev != nil {
		p.system.release(p.dev)
		p.dev = nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pcm, p.base = nil, p.pos
	p.doneOnce.Do(func() { close(p.done) })
}
