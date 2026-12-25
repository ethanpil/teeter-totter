// Package enginetest helps to test engines with real models. Such tests are
// skipped when the files they need are not there.
//
// TT_MODELS is the folder with models. Both layouts work: the app's own
// (<model id>/<path>) and a copy of Hugging Face (<repository>/<path>).
// TT_ASR is a command that is given a WAV file, the expected text and a language
// code, and prints {"text": ..., "wer": ...}.
package enginetest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/catalog"
	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

// Threads keeps tests from taking the whole computer.
const Threads = 2

// Spec returns a built-in model description.
func Spec(t testing.TB, id string) *core.ModelSpec {
	t.Helper()
	b, err := catalog.FS.ReadFile(id + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var spec core.ModelSpec
	if err := json.Unmarshal(b, &spec); err != nil {
		t.Fatal(err)
	}
	return &spec
}

// Options returns what the app passes to an engine. It skips the test when a
// file that the choice needs is missing.
func Options(t testing.TB, spec *core.ModelSpec, choice core.Choice) core.LoadOptions {
	t.Helper()
	dir := os.Getenv("TT_MODELS")
	if dir == "" {
		t.Skip("TT_MODELS is not set")
	}
	find := func(path string) (string, error) { return find(dir, spec, path) }
	for _, f := range spec.Needed(choice) {
		if _, err := find(f.Path); err != nil {
			t.Skip(err)
		}
	}
	return core.LoadOptions{Spec: spec, Choice: choice, File: find, Threads: Threads}
}

func find(dir string, spec *core.ModelSpec, path string) (string, error) {
	i := slices.IndexFunc(spec.Files, func(f core.File) bool { return f.Path == path })
	if i < 0 {
		return "", fmt.Errorf("%s is not in the description of %s", path, spec.ID)
	}
	f := spec.Files[i]
	remote := f.Remote
	if remote == "" {
		remote = f.Path
	}
	for _, p := range []string{filepath.Join(dir, spec.ID, f.Path), filepath.Join(dir, spec.Sources[f.Source].Repo, remote)} {
		st, err := os.Stat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if st.Size() != f.Bytes {
			return "", fmt.Errorf("%s has %d bytes, want %d", p, st.Size(), f.Bytes)
		}
		return filepath.Abs(p)
	}
	return "", fmt.Errorf("%s is not in %s", path, dir)
}

// Load starts the engine of spec, and closes it when the test ends.
func Load(t testing.TB, spec *core.ModelSpec, choice core.Choice) core.Engine {
	t.Helper()
	kind, ok := core.EngineByName(spec.Engine)
	if !ok {
		t.Fatalf("engine %q is not registered", spec.Engine)
	}
	e, err := kind.New(t.Context(), Options(t, spec, choice))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Error(err)
		}
	})
	return e
}

// Input returns text with every control at its default, as the app does it.
func Input(spec *core.ModelSpec, choice core.Choice, text string) core.Input {
	in := core.Input{
		Spans:    []core.Span{{Text: text}},
		Language: choice.Language,
		Voice:    choice.Voice,
		Settings: map[string]float64{},
	}
	for _, c := range spec.Controls {
		in.Settings[c.ID] = c.Default
	}
	if v := spec.Voice(choice.Voice); v != nil {
		if len(v.Speakers) > 0 {
			in.Speaker = v.Speakers[0].ID
		}
		for id, value := range v.Defaults {
			in.Settings[id] = value
		}
	}
	return in
}

// Speak returns the whole sound of one section.
func Speak(t testing.TB, e core.Engine, in core.Input) ([]float32, core.Trace) {
	t.Helper()
	var pcm []float32
	trace, err := e.Speak(t.Context(), in, func(p []float32) error {
		pcm = append(pcm, p...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return pcm, trace
}

// WordErrors has the sound transcribed and returns the share of words that
// differ from reference. It skips the test when TT_ASR is not set. The sound is
// kept in TT_AUDIO when that is a folder, for people who want to listen.
func WordErrors(t testing.TB, pcm []float32, rate int, reference, language string) float64 {
	t.Helper()
	command := strings.Fields(os.Getenv("TT_ASR"))
	if len(command) == 0 {
		t.Skip("TT_ASR is not set")
	}
	dir := os.Getenv("TT_AUDIO")
	if dir == "" {
		dir = t.TempDir()
	}
	path := filepath.Join(dir, strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+".wav")
	if err := writeWAV(path, pcm, rate); err != nil {
		t.Fatal(err)
	}
	b, err := exec.CommandContext(t.Context(), command[0], append(command[1:], path, reference, language)...).Output()
	if err != nil {
		t.Fatalf("%v: %v", command, describe(err))
	}
	var heard struct {
		Text string
		WER  *float64
	}
	if err := json.Unmarshal(b, &heard); err != nil || heard.WER == nil {
		t.Fatalf("unexpected answer %q: %v", b, err)
	}
	t.Logf("%.1f s, %.0f%% word errors, heard %q", float64(len(pcm))/float64(rate), *heard.WER*100, heard.Text)
	return *heard.WER
}

func describe(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return fmt.Errorf("%w: %s", err, exit.Stderr)
	}
	return err
}

func writeWAV(path string, pcm []float32, rate int) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	w, err := sound.NewWAVWriter(f, rate)
	if err != nil {
		return err
	}
	return errors.Join(w.WriteFloat32(pcm), w.Close())
}

// Recording writes a recording for a cloned voice, and returns its path.
func Recording(t testing.TB, dir string, pcm []float32, rate int) string {
	t.Helper()
	path := filepath.Join(dir, "Großmutter 声.wav")
	if err := writeWAV(path, pcm, rate); err != nil {
		t.Fatal(err)
	}
	return path
}

// Pitch is the middle of the pitches found in stretches of 40 ms, in Hz, or 0.
func Pitch(pcm []float32, rate int) float64 {
	size := rate / 25
	var found []float64
	for from := 0; from+2*size <= len(pcm); from += size {
		if sound.RMS(pcm[from:from+size]) < 0.02 {
			continue
		}
		best, lag := 0.0, 0
		for l := rate / 400; l <= rate/60; l++ {
			if r := alike(pcm[from:from+size], pcm[from+l:from+l+size]); r > best+0.02 { // the shortest of equals
				best, lag = r, l
			}
		}
		if best > 0.7 {
			found = append(found, float64(rate)/float64(lag))
		}
	}
	if len(found) == 0 {
		return 0
	}
	slices.Sort(found)
	return found[len(found)/2]
}

// alike returns 1 for two stretches of the same shape.
func alike(a, b []float32) float64 {
	product, aa, bb := 0.0, 0.0, 0.0
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		product, aa, bb = product+x*y, aa+x*x, bb+y*y
	}
	return product / math.Sqrt(aa*bb+1e-9)
}

// Stops checks that Speak ends soon after ctx is cancelled and when emit fails.
// The speech of in should take a second or more to make.
func Stops(t testing.TB, e core.Engine, in core.Input) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var cancelled time.Time
	time.AfterFunc(100*time.Millisecond, func() {
		cancelled = time.Now()
		cancel()
	})
	_, err := e.Speak(ctx, in, func([]float32) error { return nil })
	late := time.Since(cancelled)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: got %v", err)
	}
	t.Logf("stopped %v after the cancel", late)
	if late > time.Second {
		t.Errorf("stopped only %v after the cancel", late)
	}

	full := errors.New("disk full")
	calls := 0
	_, err = e.Speak(t.Context(), in, func([]float32) error { calls++; return full })
	if !errors.Is(err, full) || calls != 1 {
		t.Errorf("emit failed: got %v after %d calls", err, calls)
	}
}
