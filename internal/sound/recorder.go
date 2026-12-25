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

// Recorder records a microphone as it is: no echo cancelling, gain control or
// noise suppression, because voice cloning wants the plain voice.
type Recorder struct {
	rate int
	once sync.Once
	dev  *malgo.Device

	mu   sync.Mutex
	pcm  []float32
	max  int
	peak float32
	lost bool
}

// RecordOptions for Record.
type RecordOptions struct {
	Microphone string // Microphone.ID; "" is the system's default
	SampleRate int
	Limit      time.Duration // what comes after it is dropped
}

// Record starts recording. Ask for permission first (RequestMicrophone).
func (s *System) Record(o RecordOptions) (*Recorder, error) {
	r := &Recorder{rate: o.SampleRate, max: int(o.Limit.Seconds() * float64(o.SampleRate))}
	dev, err := s.openMicrophone(o.Microphone, o.SampleRate, r.take, r.stopped)
	if err != nil {
		return nil, core.Userf(err, "The microphone could not be opened. Check that it is connected and that this app may use it.")
	}
	r.dev = dev
	if err := dev.Start(); err != nil {
		dev.Uninit()
		return nil, core.Userf(err, "The microphone could not be started. Another program may be using it.")
	}
	return r, nil
}

func (r *Recorder) take(_, in []byte, _ uint32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := 0; i+4 <= len(in) && len(r.pcm) < r.max; i += 4 {
		v := finite(math.Float32frombits(binary.LittleEndian.Uint32(in[i:])))
		r.pcm = append(r.pcm, v)
		r.peak = max(r.peak, v, -v)
	}
}

func (r *Recorder) stopped() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lost = true
}

// RecorderState is what a recording screen shows.
type RecorderState struct {
	Length time.Duration
	Level  float64 // peak since the last call, 0 to 1
	Full   bool    // the limit was reached
	Lost   bool    // the microphone went away; what was recorded is kept
}

// State returns the current state. Poll it 10 to 20 times a second.
func (r *Recorder) State() RecorderState {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := RecorderState{
		Length: time.Duration(float64(len(r.pcm)) / float64(r.rate) * float64(time.Second)),
		Level:  float64(r.peak),
		Full:   len(r.pcm) >= r.max,
		Lost:   r.lost,
	}
	r.peak = 0
	return s
}

// Stop ends the recording and returns it, or ErrNoSound if there was only
// silence. It must be called once in any case, to release the microphone.
func (r *Recorder) Stop() (Clip, error) {
	r.once.Do(r.dev.Uninit)
	r.mu.Lock()
	defer r.mu.Unlock()
	if Peak(r.pcm) == 0 {
		return Clip{}, ErrNoSound
	}
	return Clip{r.pcm, r.rate}, nil
}
