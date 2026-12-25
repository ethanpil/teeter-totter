//go:build cgo

package sound

import (
	"math"
	"os"
	"testing"
	"time"
)

// openLoopback needs a sound server whose default microphone hears its default
// output, such as PulseAudio with module-null-sink. See docs/BUILDING.md.
func openLoopback(t *testing.T) *System {
	t.Helper()
	if os.Getenv("TT_AUDIO_LOOPBACK") == "" {
		t.Skip("set TT_AUDIO_LOOPBACK=1 where the microphone hears the output")
	}
	s, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func TestLoopback(t *testing.T) {
	s := openLoopback(t)
	mics, err := s.Microphones()
	if err != nil || len(mics) == 0 {
		t.Fatal("no microphone:", err)
	}
	t.Log(mics)
	for _, rate := range []int{22050, 24000, 44100} {
		const recRate = 48000
		rec, err := s.Record(RecordOptions{Microphone: mics[0].ID, SampleRate: recRate, Limit: 20 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		p, err := s.NewPlayer(PlayerOptions{SampleRate: rate})
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Play(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
		if st := p.State(); !st.Waiting || !st.Playing {
			t.Errorf("%d: expected waiting, got %+v", rate, st)
		}
		pcm := tone(440, rate, rate*3/2, 0.5) // in late pieces, like a slow model
		for i := range 3 {
			p.Append(pcm[i*len(pcm)/3 : (i+1)*len(pcm)/3])
			time.Sleep(300 * time.Millisecond)
		}
		p.Finish()
		select {
		case <-p.Done():
		case <-time.After(5 * time.Second):
			t.Fatalf("%d: not finished: %+v", rate, p.State())
		}
		time.Sleep(200 * time.Millisecond)
		if p.dev.IsStarted() {
			t.Error("the device still runs after the end")
		}
		p.Close()
		clip, err := rec.Stop()
		if err != nil {
			t.Fatal(err)
		}
		secs := RMS(clip.PCM) * RMS(clip.PCM) / (0.5 * 0.5 / 2) * clip.Seconds() // by its energy
		tone := purity(clip) * clip.Seconds() / secs                             // less if there are gaps
		t.Logf("%d Hz: recorded %.2fs, tone %.3fs, share at 440 Hz %.4f", rate, clip.Seconds(), secs, tone)
		if math.Abs(secs-1.5) > 0.05 || tone < 0.95 {
			t.Errorf("%d: tone damaged", rate)
		}
	}
}

// purity returns what share of a whole clip is a steady 440 Hz tone.
func purity(c Clip) float64 {
	var energy, sin, cos float64
	for i, v := range c.PCM {
		w := 2 * math.Pi * 440 * float64(i) / float64(c.SampleRate)
		energy += float64(v) * float64(v)
		sin += float64(v) * math.Sin(w)
		cos += float64(v) * math.Cos(w)
	}
	return (sin*sin + cos*cos) * 2 / energy / float64(len(c.PCM))
}

func TestPauseAndReplay(t *testing.T) {
	s := openLoopback(t)
	p, err := s.NewPlayer(PlayerOptions{SampleRate: 24000})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.Append(tone(440, 24000, 24000, 0.5))
	p.Finish()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(p.Play())
	for p.State().Position < 300*time.Millisecond { // PulseAudio's null sink takes 2 s to get going
		time.Sleep(10 * time.Millisecond)
	}
	begin := time.Now()
	check(p.Pause())
	at := p.State()
	if t.Logf("Pause took %s", time.Since(begin)); !p.faded() {
		t.Error("no fade out before the pause")
	}
	time.Sleep(200 * time.Millisecond)
	if st := p.State(); st.Playing || st.Lost || st.Position != at.Position || p.dev.IsStarted() {
		t.Errorf("paused: %+v, before %+v", st, at)
	}
	check(p.Play())
	<-p.Done()
	check(p.Play()) // again from the beginning
	time.Sleep(200 * time.Millisecond)
	if st := p.State(); !st.Playing || st.Position == 0 || st.Position > 600*time.Millisecond {
		t.Errorf("replay: %+v", st)
	}
	check(p.Stop())
	if st := p.State(); st.Playing || st.Position != 0 {
		t.Errorf("stopped: %+v", st)
	}
}

func TestSilentMicrophone(t *testing.T) {
	s := openLoopback(t)
	r, err := s.Record(RecordOptions{SampleRate: 24000, Limit: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	st := r.State()
	for end := time.Now().Add(5 * time.Second); !st.Full && time.Now().Before(end); st = r.State() {
		time.Sleep(50 * time.Millisecond)
	}
	if !st.Full || st.Level != 0 || st.Length != 200*time.Millisecond {
		t.Errorf("%+v", st)
	}
	for range 2 {
		if _, err := r.Stop(); err != ErrNoSound {
			t.Error("want ErrNoSound, got", err)
		}
	}
	if _, err := s.Record(RecordOptions{Microphone: "zz", SampleRate: 24000}); err == nil {
		t.Error("bad microphone id accepted")
	}
}
