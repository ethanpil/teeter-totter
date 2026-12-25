package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/lame"
	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/store"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
	"github.com/ethanpil/teeter-totter/internal/voices"
	"github.com/ethanpil/teeter-totter/licences"
)

// SelfTest checks that everything shipped with this copy of the app is there
// and works: it speaks a sentence with the bundled model, saves it as MP3 and
// makes a voice of it, as if it was a recording.
// The report tells how far it came.
func SelfTest() (report string, err error) {
	var out strings.Builder
	dir, err := os.MkdirTemp("", "teeter-totter-*")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	for _, step := range []struct {
		name string
		run  func(dir string) (string, error)
	}{
		{"native libraries", func(string) (string, error) { return "", prepareNative() }},
		{"MP3 encoder", testMP3},
		{"licences", func(string) (string, error) { _, err := licences.Text(); return "", err }},
		{"speech", testSpeech},
		{"own voices", testVoice},
	} {
		detail, err := step.run(dir)
		if err != nil {
			fmt.Fprintf(&out, "%s: failed\n", step.name)
			return out.String(), fmt.Errorf("%s: %w", step.name, err)
		}
		fmt.Fprintf(&out, "%s: ok %s\n", step.name, detail)
	}
	return out.String(), nil
}

func testMP3(string) (string, error) {
	const rate = 24000
	tone := make([]float32, rate)
	for i := range tone {
		tone[i] = float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/rate))
	}
	var b bytes.Buffer
	w, err := lame.NewWriter(&b, lame.Options{SampleRate: rate, Bitrate: 64})
	if err != nil {
		return "", err
	}
	if err := errors.Join(w.WriteFloat32(tone), w.Close()); err != nil {
		return "", err
	}
	if b.Len() < 4000 {
		return "", fmt.Errorf("one second became only %d bytes", b.Len())
	}
	return "", nil
}

// spokenFile goes from one step to the next.
const spokenFile = "spoken.mp3"

// testShell has no window and no person: it only waits for the end of a job.
type testShell struct{ ended chan core.JobUpdate }

func (s testShell) Emit(_ string, data any) {
	if u, ok := data.(core.JobUpdate); ok && (u.State == core.JobDone || u.State == core.JobFailed || u.State == core.JobCancelled) {
		s.ended <- u
	}
}
func (testShell) OpenFile(_, _, _ string) (string, error)    { return "", nil }
func (testShell) SaveFile(_, _, _, _ string) (string, error) { return "", nil }
func (testShell) PickFolder(_, _ string) (string, error)     { return "", nil }
func (testShell) ShowInFolder(string) error                  { return nil }
func (testShell) OpenFolder(string) error                    { return nil }
func (testShell) OpenURL(string) error                       { return nil }
func (testShell) Dark() bool                                 { return false }
func (testShell) Server() bool                               { return false }

func testSpeech(dir string) (string, error) {
	data, _, err := store.Open(filepath.Join(dir, "data"))
	if err != nil {
		return "", err
	}
	if _, err := data.UpdateSettings(func(s *core.Settings) {
		s.HistoryDir, s.ModelsDir = filepath.Join(dir, "history"), filepath.Join(dir, "models")
		s.Autoplay = false
	}); err != nil {
		return "", err
	}
	shell := testShell{ended: make(chan core.JobUpdate, 1)}
	a, err := New(Options{Store: data, Shell: shell, Version: "dev", Machine: sysinfo.Machine})
	if err != nil {
		return "", err
	}
	defer a.Close()
	req, err := a.bundledRequest()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if _, err := a.Synth.Generate(req); err != nil {
		return "", err
	}
	var end core.JobUpdate
	select {
	case end = <-shell.ended:
	case <-ctx.Done():
		return "", errors.New("the speech was not ready after 3 minutes")
	}
	if end.State != core.JobDone {
		return "", fmt.Errorf("%s %s", end.Error, end.Trace.ErrorDetail)
	}
	if err := os.Rename(end.Clip.Path, filepath.Join(dir, spokenFile)); err != nil {
		return "", err
	}
	clip, err := sound.Load(filepath.Join(dir, spokenFile), time.Minute)
	if err != nil {
		return "", err
	}
	if level := sound.RMS(clip.PCM); clip.Seconds() < 1 || level < 0.005 {
		return "", fmt.Errorf("%.2f s of sound at level %.4f is not speech", clip.Seconds(), level)
	}
	return fmt.Sprintf("%s, %.1f s of sound in %.1f s", end.Clip.ModelName, end.Clip.Seconds, end.Clip.SpentSecs), nil
}

// testVoice makes a voice of the file from testSpeech.
func testVoice(dir string) (string, error) {
	shelf := voices.Open(filepath.Join(dir, "voices"), filepath.Join(dir, "takes"))
	take, err := shelf.Add(filepath.Join(dir, spokenFile))
	if err != nil {
		return "", err
	}
	if !take.Usable {
		return "", fmt.Errorf("the recording was refused: %+v", take.Findings)
	}
	voice, err := shelf.Create(core.NewVoice{Take: take.ID, Name: "Test", Language: "en", Level: true, Agreed: true})
	if err != nil {
		return "", err
	}
	_, _, err = shelf.Clone(voice.ID)
	return "", err
}

// bundledRequest asks the model that ships with the app for a sentence.
func (a *App) bundledRequest() (core.SynthRequest, error) {
	for _, spec := range a.catalog.Models() {
		state, err := a.catalog.State(spec.ID)
		if err != nil {
			return core.SynthRequest{}, err
		}
		if !state.Bundled {
			continue
		}
		for _, variant := range spec.Variants {
			c := core.Choice{Variant: variant.ID, Language: spec.DefaultLanguage, Voice: spec.Voices[0].ID}
			missing, err := a.catalog.Missing(a.ctx, spec.ID, c)
			if err != nil {
				return core.SynthRequest{}, err
			}
			if len(missing) == 0 {
				return core.SynthRequest{
					Model: spec.ID, Variant: c.Variant, Language: c.Language, Voice: c.Voice, Format: "mp3", Seed: 1,
					// Long enough to pass as a recording of somebody.
					Text: "Teeter Totter is ready to speak. It has found its voice, and it can make a new one from a recording. " +
						"This sentence is here because a copy needs a little more than five seconds of speech.",
				}, nil
			}
		}
	}
	return core.SynthRequest{}, errors.New("no model ships with this copy")
}
