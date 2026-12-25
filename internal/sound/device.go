//go:build cgo

package sound

import (
	"errors"
	"runtime"
	"unsafe"

	"github.com/gen2brain/malgo"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// System is the connection to the computer's sound devices, through miniaudio:
// WASAPI on Windows, Core Audio on macOS, PulseAudio or ALSA on Linux. Create one
// per process.
type System struct{ ctx *malgo.AllocatedContext }

// Open connects to the sound system.
func Open() (*System, error) {
	ctx, err := malgo.InitContext(backends(), malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, core.Userf(err, "The sound system of this computer did not respond.")
	}
	return &System{ctx}, nil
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
	return malgo.InitDevice(s.ctx.Context, c, malgo.DeviceCallbacks{Data: take, Stop: stopped})
}

func (s *System) openSpeakers(sampleRate int, fill malgo.DataProc, stopped malgo.StopProc) (*malgo.Device, error) {
	c := deviceConfig(malgo.Playback, sampleRate)
	c.Playback.Format = malgo.FormatF32
	c.Playback.Channels = 1 // miniaudio copies mono to every channel
	return malgo.InitDevice(s.ctx.Context, c, malgo.DeviceCallbacks{Data: fill, Stop: stopped})
}

// ErrNoSound means that the microphone delivered nothing but digital silence,
// which is what macOS and Windows do when access is refused.
var ErrNoSound error = &core.UserError{
	Message: "The microphone delivered no sound. Check that it is switched on and that this app may use it.",
	Cause:   errors.New("every sample is zero"),
}
