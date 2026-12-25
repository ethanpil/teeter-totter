//go:build cgo

package sound

import (
	"errors"
	"log/slog"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/gen2brain/malgo"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// System is the connection to the computer's sound devices, through miniaudio:
// WASAPI on Windows, Core Audio on macOS, PulseAudio or ALSA on Linux. Create one
// per process.
type System struct {
	ctx  *malgo.AllocatedContext
	open atomic.Int32 // devices that are not freed yet
}

// releaseTime is how long to wait for a device that is no longer needed. The
// drivers of one that was unplugged may never answer.
const releaseTime = 2 * time.Second

// Open connects to the sound system.
func Open() (*System, error) {
	ctx, err := malgo.InitContext(backends(), malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, core.Userf(err, "The sound system of this computer did not respond.")
	}
	return &System{ctx: ctx}, nil
}

// backends leaves out miniaudio's null device, which would pretend to play.
func backends() []malgo.Backend {
	switch runtime.GOOS {
	case "windows":
		return []malgo.Backend{malgo.BackendWasapi, malgo.BackendDsound, malgo.BackendWinmm}
	case "darwin":
		return []malgo.Backend{malgo.BackendCoreaudio}
	}
	return []malgo.Backend{malgo.BackendPulseaudio, malgo.BackendAlsa}
}

// Close disconnects. Close every Player and Recorder first.
func (s *System) Close() error {
	if s.open.Load() > 0 { // it still uses the connection
		return errors.New("a sound device does not respond, so the sound system stays open")
	}
	err := s.ctx.Uninit()
	s.ctx.Free()
	return err
}

// Microphone is one recording device. ID can be stored in the settings.
type Microphone struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// Microphones lists the recording devices.
func (s *System) Microphones() ([]Microphone, error) {
	list, err := s.ctx.Devices(malgo.Capture)
	if err != nil {
		return nil, core.Userf(err, "The microphones of this computer could not be listed.")
	}
	out := make([]Microphone, len(list))
	for i, d := range list {
		out[i] = Microphone{d.ID.String(), d.Name(), d.IsDefault != 0}
	}
	return out, nil
}

// deviceConfig returns what playing and recording have in common.
func deviceConfig(kind malgo.DeviceType, sampleRate int) malgo.DeviceConfig {
	c := malgo.DefaultDeviceConfig(kind)
	c.SampleRate = uint32(sampleRate) // miniaudio resamples for the device
	c.PeriodSizeInMilliseconds = 50   // 150 ms in all. The model keeps the processor busy, so
	c.Periods = 3                     // surviving a late callback matters more than a quick start.
	c.Resampling.Linear.LpfOrder = 8  // the steepest that miniaudio has
	return c
}

func (s *System) openMicrophone(id string, sampleRate int, take malgo.DataProc, stopped malgo.StopProc) (*malgo.Device, error) {
	c := deviceConfig(malgo.Capture, sampleRate)
	c.Capture.Format = malgo.FormatF32
	c.Capture.Channels = 1
	if id != "" {
		device, err := malgo.ParseDeviceID(id)
		if err != nil {
			return nil, err
		}
		c.Capture.DeviceID = unsafe.Pointer(&device) // InitDevice makes a copy
	}
	return s.openDevice(c, malgo.DeviceCallbacks{Data: take, Stop: stopped})
}

func (s *System) openSpeakers(sampleRate int, fill malgo.DataProc, stopped malgo.StopProc) (*malgo.Device, error) {
	c := deviceConfig(malgo.Playback, sampleRate)
	c.Playback.Format = malgo.FormatF32
	c.Playback.Channels = 1 // miniaudio copies mono to every channel
	return s.openDevice(c, malgo.DeviceCallbacks{Data: fill, Stop: stopped})
}

func (s *System) openDevice(c malgo.DeviceConfig, calls malgo.DeviceCallbacks) (*malgo.Device, error) {
	dev, err := malgo.InitDevice(s.ctx.Context, c, calls)
	if err == nil {
		s.open.Add(1)
	}
	return dev, err
}

// release stops a device and frees it. When that takes too long, it goes on in
// the background.
func (s *System) release(dev *malgo.Device) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		// Without this, PulseAudio waits for the next sound, which never comes when
		// the device is gone. Elsewhere it is not needed, and Core Audio could wait.
		if runtime.GOOS == "linux" {
			if err := dev.Stop(); err != nil {
				slog.Warn("sound device not stopped", "error", err)
			}
		}
		dev.Uninit()
		s.open.Add(-1)
	}()
	select {
	case <-done:
	case <-time.After(releaseTime):
		slog.Warn("a sound device does not respond")
	}
}

// ErrNoSound means that the microphone delivered nothing but digital silence,
// which is what macOS and Windows do when access is refused.
var ErrNoSound error = &core.UserError{
	Message: "The microphone delivered no sound. Check that it is switched on and that this app may use it.",
	Cause:   errors.New("every sample is zero"),
}
