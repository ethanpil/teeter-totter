package app

import (
	"context"
	"path/filepath"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/voices"
)

// VoiceService records and keeps cloned voices.
type VoiceService struct{ a *App }

func voiceURL(v core.ClonedVoice) core.ClonedVoice {
	if !v.Missing {
		v.URL = voicesPath + v.ID + ".wav"
	}
	return v
}

func (a *App) takeURL(t core.Take, err error) (core.Take, error) {
	if err != nil {
		return core.Take{}, err
	}
	path, err := a.voices.TakeFile(t.ID)
	if err != nil {
		return core.Take{}, err
	}
	t.URL = takesPath + t.ID + filepath.Ext(path) // the page needs the kind of file
	return t, nil
}

// List returns the cloned voices by name.
func (s *VoiceService) List() ([]core.ClonedVoice, error) {
	list, err := s.a.voices.List()
	for i := range list {
		list[i] = voiceURL(list[i])
	}
	return list, err
}

// Scripts returns texts to read aloud for a recording, in several languages.
func (s *VoiceService) Scripts() []core.ReadingScript { return voices.Scripts() }

// Microphones lists what can be recorded from. It does not ask for permission.
func (s *VoiceService) Microphones() (core.Microphones, error) {
	system, err := s.a.soundSystem()
	if err != nil {
		return core.Microphones{}, err
	}
	found, err := system.Microphones()
	if err != nil {
		return core.Microphones{}, err
	}
	out := core.Microphones{Access: string(sound.MicrophonePermission()), List: []core.Microphone{}}
	for _, m := range found {
		out.List = append(out.List, core.Microphone(m))
	}
	return out, nil
}

// AskMicrophone has the system ask for permission, if it does that, and waits
// for the answer.
func (s *VoiceService) AskMicrophone(ctx context.Context) (core.Microphones, error) {
	sound.RequestMicrophone(ctx)
	return s.Microphones()
}

// OpenMicrophoneSettings opens the page of the system settings where access to
// the microphone is allowed.
func (s *VoiceService) OpenMicrophoneSettings() error {
	if sound.MicrophoneSettings == "" {
		return core.Userf(nil, "Open the sound settings of your computer to choose or switch on a microphone.")
	}
	return s.a.shell.OpenURL(sound.MicrophoneSettings)
}

// Record switches a microphone on; "" is the one the system uses. language is
// the one of the text that will be read aloud. Live sound stops, so that it is
// not recorded.
func (s *VoiceService) Record(microphone, language string) error {
	if sound.RequestMicrophone(s.a.ctx) == sound.PermissionDenied {
		return core.Userf(nil, "Teeter Totter may not use the microphone. Allow it in the settings of your computer and try again.")
	}
	return s.a.booth.Start(microphone, language)
}

// StopRecording ends the recording and returns it. A recording that ended by
// itself is returned as well.
func (s *VoiceService) StopRecording() (core.Take, error) { return s.a.takeURL(s.a.booth.Stop()) }

// CancelRecording ends the recording and forgets it.
func (s *VoiceService) CancelRecording() error { return s.a.booth.Cancel() }

// OpenRecording shows the open dialog; nil means it was closed.
func (s *VoiceService) OpenRecording() (*core.Take, error) {
	path, err := s.a.shell.OpenFile("Open a recording", "Recordings", "*.wav;*.mp3")
	if err != nil || path == "" {
		return nil, err
	}
	t, err := s.AddRecording(path)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// AddRecording is OpenRecording for a file that was dropped on the window.
func (s *VoiceService) AddRecording(path string) (core.Take, error) {
	return s.a.takeURL(s.a.voices.Add(path))
}

// Takes returns the recordings that are not a voice yet, also those from
// before a restart, oldest first.
func (s *VoiceService) Takes() ([]core.Take, error) {
	list, err := s.a.voices.Takes()
	for i := range list {
		if t, err := s.a.takeURL(list[i], nil); err == nil { // else it was discarded just now
			list[i] = t
		}
	}
	return list, err
}

// Discard deletes a take.
func (s *VoiceService) Discard(take string) error { return s.a.voices.Discard(take) }

// Create makes a voice of a take. The person must have agreed.
func (s *VoiceService) Create(v core.NewVoice) (core.ClonedVoice, error) {
	made, err := s.a.voices.Create(v)
	if err != nil {
		return core.ClonedVoice{}, err
	}
	s.a.shell.Emit(EventVoices, made.ID)
	return voiceURL(made), nil
}

// Rename gives a voice another name.
func (s *VoiceService) Rename(id, name string) (core.ClonedVoice, error) {
	v, err := s.a.voices.Rename(id, name)
	if err != nil {
		return core.ClonedVoice{}, err
	}
	s.a.shell.Emit(EventVoices, id)
	return voiceURL(v), nil
}

// Delete removes a voice for good. Clips made with it stay.
func (s *VoiceService) Delete(id string) error {
	if err := s.a.voices.Delete(id); err != nil {
		return err
	}
	s.a.shell.Emit(EventVoices, id)
	return nil
}

// Preview speaks a short text and returns its address; nothing is saved in the
// history. Besides the id of a voice, r.Clone can be "take:<id>" for a take as
// it was recorded, and "take:<id>:level" for one with its loudness evened out.
//
// When the page cancels the call, the address is "" and there is no error: Wails
// throws an error that comes after a cancel at the page, where nothing can catch it.
func (s *VoiceService) Preview(ctx context.Context, r core.SynthRequest) (string, error) {
	url, err := s.a.previews.add(func(path string) error { return s.a.runner.Preview(ctx, r, path) })
	if ctx.Err() != nil {
		return "", nil
	}
	return url, err
}

// openMicrophone is called by the booth. The mark keeps a clip that is made
// meanwhile from being played into the recording.
func (a *App) openMicrophone(id string) (voices.Recorder, error) {
	if a.ctx.Err() != nil {
		return nil, core.Userf(nil, "Teeter Totter is closing.")
	}
	system, err := a.soundSystem()
	if err != nil {
		return nil, err
	}
	a.micOn.Store(true) // before Silence: what opens the speakers later sees it
	a.runner.Silence()
	rec, err := system.Record(sound.RecordOptions{Microphone: id, SampleRate: voices.RecordRate, Limit: voices.RecordLimit})
	if err != nil {
		a.micOn.Store(false)
		return nil, err // not a nil *sound.Recorder inside the interface
	}
	return rec, nil
}

func (a *App) recordingChanged(u core.RecordingUpdate) {
	if !u.Active {
		a.micOn.Store(false)
	}
	a.shell.Emit(EventRecording, u)
}
