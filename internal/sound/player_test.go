//go:build cgo

package sound

import (
	"encoding/binary"
	"math"
	"sync"
	"testing"
	"time"
)

// pull plays the part of the sound device: it asks for n samples.
func pull(p *Player, n int) []float32 {
	b := make([]byte, n*4)
	p.fill(b, nil, uint32(n))
	out := make([]float32, n)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return out
}

func constant(n int, v float32) []float32 {
	p := make([]float32, n)
	for i := range p {
		p[i] = v
	}
	return p
}

func TestPlayer(t *testing.T) {
	p := newPlayer(PlayerOptions{SampleRate: 1000}) // a fade is 10 samples
	if got := Peak(pull(p, 100)); got != 0 {
		t.Error("played before Play:", got)
	}
	p.playing = true // Play without a device
	pull(p, 100)
	if s := p.State(); !s.Waiting || !s.Playing || s.Position != 0 {
		t.Errorf("without sound: %+v", s)
	}

	p.Append(constant(1000, 0.5))
	got := pull(p, 100)
	if got[0] > 0.1 || math.Abs(float64(got[50]-0.5)) > 1e-3 {
		t.Errorf("no fade in: %f, then %f", got[0], got[50])
	}
	s := p.State()
	if s.Waiting || s.Position != 100*time.Millisecond || s.Duration != time.Second || math.Abs(s.Level-0.5) > 1e-3 {
		t.Errorf("playing: %+v", s)
	}

	p.SetVolume(0.5)
	got = pull(p, 100)
	if got[0] < 0.4 || math.Abs(float64(got[50]-0.25)) > 1e-3 {
		t.Errorf("volume: %f, then %f", got[0], got[50])
	}

	p.playing = false
	got = pull(p, 100)
	if got[0] == 0 || got[50] != 0 || !p.faded() {
		t.Errorf("no fade out: %f, then %f", got[0], got[50])
	}
	at := p.State().Position
	if pull(p, 100); p.State().Position != at || p.State().Level != 0 {
		t.Error("moved while paused")
	}

	p.playing = true
	p.Seek(950 * time.Millisecond)
	p.Finish()
	pull(p, 100)
	select {
	case <-p.Done():
		t.Error("done before the device can have played the end")
	default:
	}
	pull(p, 300)
	select {
	case <-p.Done():
	default:
		t.Error("not done")
	}
	if s := p.State(); s.Playing || s.Waiting || s.Position != s.Duration {
		t.Errorf("at the end: %+v", s)
	}
}

// Live playback pauses a player that waits, so one that goes on with new sound
// must not claim to be waiting still.
func TestPlayAfterWaiting(t *testing.T) {
	p := newPlayer(PlayerOptions{SampleRate: 1000})
	p.begin()
	if pull(p, 100); !p.State().Waiting {
		t.Fatal("does not wait")
	}
	p.playing = false // Pause without a device
	p.Append(constant(1000, 0.5))
	p.begin()
	if s := p.State(); s.Waiting || !s.Playing {
		t.Errorf("%+v", s)
	}
}

func TestPlayerSeekLimits(t *testing.T) {
	p := newPlayer(PlayerOptions{SampleRate: 1000})
	p.Append(make([]float32, 500))
	for in, want := range map[time.Duration]time.Duration{
		-time.Second: 0, time.Hour: 500 * time.Millisecond, 200 * time.Millisecond: 200 * time.Millisecond,
	} {
		if p.Seek(in); p.State().Position != want {
			t.Errorf("Seek(%s) went to %s", in, p.State().Position)
		}
	}
}

func TestPlayerForgets(t *testing.T) {
	p := newPlayer(PlayerOptions{SampleRate: 1000, KeepBehind: time.Second})
	p.playing = true
	for i := range 100 { // 100 s of sound, played as it comes
		p.Append(constant(1000, float32(i)/100))
		if got := pull(p, 1000)[999]; math.Abs(float64(got)-float64(i)/100) > 1e-3 {
			t.Fatalf("second %d plays %f", i, got)
		}
	}
	if len(p.pcm) > 5000 {
		t.Errorf("%d samples kept", len(p.pcm))
	}
	if s := p.State(); s.Position != 100*time.Second || s.Duration != 100*time.Second {
		t.Errorf("%+v", s)
	}
	p.Seek(99500 * time.Millisecond)
	if got := pull(p, 100)[99]; math.Abs(float64(got)-0.99) > 1e-3 {
		t.Errorf("a second back plays %f", got)
	}
	if p.Seek(0); p.State().Position < 90*time.Second {
		t.Error("went back to forgotten sound")
	}
}

func TestPlayerLostDevice(t *testing.T) {
	p := newPlayer(PlayerOptions{SampleRate: 1000})
	if p.stopped(); p.State().Lost {
		t.Error("a normal stop counts as lost")
	}
	p.playing = true
	if p.stopped(); !p.State().Lost || p.State().Playing {
		t.Errorf("%+v", p.State())
	}
}

func TestPlayerClosed(t *testing.T) {
	p := newPlayer(PlayerOptions{SampleRate: 1000})
	p.Append(make([]float32, 100))
	p.Close()
	p.Close()
	<-p.Done()
	if p.Play() == nil {
		t.Error("played after Close")
	}
	if err := p.Stop(); err != nil {
		t.Error(err)
	}
}

func TestPlayerConcurrent(t *testing.T) {
	p := newPlayer(PlayerOptions{SampleRate: 24000, KeepBehind: 100 * time.Millisecond})
	p.playing = true
	var wg sync.WaitGroup
	for _, f := range []func(){
		func() { p.Append(make([]float32, 2400)) },
		func() { pull(p, 1200) },
		func() { p.Seek(time.Second) },
		func() { p.State() },
		func() { p.SetVolume(0.3) },
	} {
		wg.Go(func() {
			for range 500 {
				f()
			}
		})
	}
	wg.Wait()
}
