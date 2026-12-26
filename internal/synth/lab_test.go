package synth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/catalog"
	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/fit"
	"github.com/ethanpil/teeter-totter/internal/library"
	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/voices"
)

const labRate = 8000

// toneEngine speaks a tone of 10 ms per character, with half a second of faint
// hiss around it. Words in the text make it misbehave.
type toneEngine struct{}

// encodingTime is what toneEngine needs to take in a recording.
const encodingTime = 300 * time.Millisecond

var (
	engineLoads, engineCloses int // only the worker changes them
	engineAsleep              bool
)

func init() {
	core.RegisterEngine("tone", core.EngineType{New: func(ctx context.Context, o core.LoadOptions) (core.Engine, error) {
		if _, err := o.File("voice.bin"); err != nil {
			return nil, err
		}
		engineLoads++
		return toneEngine{}, nil
	}})
}

func (toneEngine) SampleRate(string) int { return labRate }
func (toneEngine) Asleep() bool          { return engineAsleep }
func (toneEngine) Close() error          { engineCloses++; return nil }

func (toneEngine) Speak(ctx context.Context, in core.Input, emit func([]float32) error) (core.Trace, error) {
	said := in.Text()
	prepared := 0.0
	if in.Clone != nil {
		if _, err := os.Stat(in.Clone.WAV); err != nil {
			return core.Trace{}, err
		}
		said += " as " + in.Clone.ID
		time.Sleep(encodingTime)
		prepared = encodingTime.Seconds()
	}
	switch {
	case strings.Contains(said, "panic"):
		panic("index out of range")
	case strings.Contains(said, "broken"):
		return core.Trace{}, errors.New("onnx: bad node")
	case strings.Contains(said, "silent"):
		return core.Trace{Sent: said}, emit(make([]float32, labRate))
	case strings.Contains(said, "stuck") && in.Seed < 10:
		time.Sleep(200 * time.Millisecond)
		return core.Trace{Sent: said, Incomplete: true}, emit(tone(3*labRate, 0.5))
	case strings.Contains(said, "forever"):
		<-ctx.Done()
		return core.Trace{}, ctx.Err()
	}
	time.Sleep(time.Millisecond) // the clock of Windows does not see less
	if err := emit(hiss(labRate / 2)); err != nil {
		return core.Trace{}, err
	}
	if err := emit(tone(len(said)*labRate/100, 0.5)); err != nil {
		return core.Trace{}, err
	}
	return core.Trace{Sent: said, PrepareSecs: prepared}, emit(hiss(labRate / 2))
}

func hiss(n int) []float32 {
	out := make([]float32, n)
	for i := range out {
		out[i] = 0.001 * float32(1-2*(i%2))
	}
	return out
}

func tone(n int, level float64) []float32 {
	out := make([]float32, n)
	for i := range out {
		out[i] = float32(level * math.Cos(2*math.Pi*400*float64(i)/labRate))
	}
	return out
}

type lab struct {
	*Runner
	t        *testing.T
	models   string // folder
	lib      *library.Library
	settings core.Settings
	free     uint64
	memory   int64
	player   *fakePlayer
	voices   *voices.Shelf

	mu      sync.Mutex
	changed []string // models that the screen has to look at again
	news    []core.JobUpdate
	last    chan core.JobUpdate // final updates
}

func newLab(t *testing.T) *lab { return newLabIn(t, filepath.Join(t.TempDir(), "histoire ✓")) }

func newLabIn(t *testing.T, history string) *lab {
	t.Helper()
	root := t.TempDir()
	file := []byte("a voice")
	sum := sha256.Sum256(file)
	spec := core.ModelSpec{
		ID: "tone", Name: "Tone", Engine: "tone", SampleRate: labRate, DefaultLanguage: "en-US",
		Licence:   core.Licence{Name: "MIT"},
		Languages: []core.Language{{Code: "en-US", Name: "English (US)"}},
		Controls: []core.Control{
			{ID: "speed", Label: "Speed", Type: "range", Min: 0.5, Max: 2, Step: 0.1, Default: 1, Shared: "speed"},
			{ID: "loud", Label: "Loud", Type: "toggle"},
			{ID: "steps", Label: "Steps", Type: "select", Default: 4, Options: []core.Option{{Value: 4, Label: "Few"}, {Value: 8, Label: "Many"}}},
		},
		Variants: []core.Variant{{ID: "full", Label: "Full", PeakMemoryMB: 1, RTF: 0.01}},
		Voices: []core.Voice{
			{ID: "a", Name: "Ann", Defaults: map[string]float64{"steps": 8}},
			{ID: "b", Name: "Bob", Speakers: []core.Speaker{{ID: 3, Name: "young"}, {ID: 5, Name: "old"}}},
		},
		Capabilities: core.Capabilities{Blend: true},
		Files: []core.File{
			{Path: "voice.bin", Bytes: int64(len(file)), SHA256: hex.EncodeToString(sum[:]), URLs: []string{"https://example.org/voice.bin"}},
			{Path: "b.bin", Bytes: 5_000_000, SHA256: hex.EncodeToString(sum[:]), Voices: []string{"b"}, URLs: []string{"https://example.org/b.bin"}},
		},
		Chunk: core.Chunk{Target: 40, Max: 80, Gap: 0.25},
	}
	echo := spec // the same engine for a model that can clone
	echo.ID, echo.Name, echo.Order, echo.Capabilities = "echo", "Echo", 1, core.Capabilities{Cloning: true}
	echo.Files = append(slices.Clip(echo.Files), core.File{
		Path: "encoder.bin", Bytes: int64(len(file)), SHA256: hex.EncodeToString(sum[:]), URLs: []string{"https://example.org/encoder.bin"}, Cloning: true,
	})
	design, huge := spec, spec
	design.ID, design.Name, design.Order, design.Voices = "design", "Design", 2, nil
	design.Capabilities = core.Capabilities{VoiceDesign: true}
	design.Files = spec.Files[:1]
	huge.ID, huge.Name, huge.Order = "huge", "Huge", 3
	huge.Variants = []core.Variant{{ID: "full", Label: "Full", PeakMemoryMB: 100_000, RTF: 0.01}}
	for _, s := range []core.ModelSpec{spec, echo, design, huge} {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(root, "builtin", s.ID+".json"), b)
		put(t, filepath.Join(root, "models", s.ID, "voice.bin"), file)
	}

	l := &lab{t: t, models: filepath.Join(root, "models"), free: 1 << 40, memory: 4 << 30, voices: voices.Open(filepath.Join(root, "voices"), filepath.Join(root, "takes")), last: make(chan core.JobUpdate, 20), lib: library.Open(history), settings: core.Settings{
		Format: "wav", MP3Bitrate: 64, KeepSections: true, Autoplay: true,
	}}
	cat, refused, err := catalog.Open(t.Context(), catalog.Options{
		Builtin: os.DirFS(filepath.Join(root, "builtin")), UserDir: filepath.Join(root, "user"),
		ModelsDir: filepath.Join(root, "models"), RecordFile: filepath.Join(root, "verified.json"),
	})
	if err != nil || len(refused) > 0 {
		t.Fatal(refused, err)
	}
	checker, err := fit.Open(filepath.Join(root, "fit.json"), func() (core.Machine, error) {
		return core.Machine{CPU: "test", Cores: 2, TotalMemory: 8 << 30, FreeMemory: l.memory, DefaultThreads: 2}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	l.Runner = New(Options{
		Catalog: cat, Library: l.lib, Fit: checker,
		Settings: func() core.Settings { return l.settings },
		FreeDisk: func(string) (uint64, error) { return l.free, nil },
		Prepare:  func() error { return nil },
		Clone:    l.voices.Clone,
		OpenPlayer: func(int) (Player, error) {
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.player == nil {
				return nil, core.Userf(nil, "No speakers here.")
			}
			return l.player, nil
		},
		Notify: l.note,
		ModelChanged: func(id string) {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.changed = append(l.changed, id)
		},
	})
	t.Cleanup(l.Runner.Close)
	return l
}

// changes returns the models that changed since it was last called.
func (l *lab) changes() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.changed
	l.changed = nil
	return out
}

func put(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, b, 0o600)); err != nil {
		t.Fatal(err)
	}
}

func (l *lab) note(u core.JobUpdate) {
	l.mu.Lock()
	l.news = append(l.news, u)
	l.mu.Unlock()
	if slices.Contains([]core.JobState{core.JobDone, core.JobCancelled, core.JobFailed}, u.State) {
		l.last <- u
	}
}

func request(text string) core.SynthRequest {
	return core.SynthRequest{Model: "tone", Variant: "full", Language: "en-US", Voice: "a", Text: text, Seed: 7, Format: "wav"}
}

// end waits for the end of the next job.
func (l *lab) end() core.JobUpdate {
	l.t.Helper()
	select {
	case u := <-l.last:
		return u
	case <-time.After(20 * time.Second):
		l.t.Fatal("the job did not end")
		return core.JobUpdate{}
	}
}

func (l *lab) speak(req core.SynthRequest) core.JobUpdate {
	l.t.Helper()
	if _, err := l.Generate(req); err != nil {
		l.t.Fatal(err)
	}
	return l.end()
}

// running waits until a job is past loading.
func (l *lab) running() {
	l.t.Helper()
	for range 2000 {
		l.mu.Lock()
		n := len(l.news)
		ok := n > 0 && l.news[n-1].State == core.JobRunning
		l.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(time.Millisecond)
	}
	l.t.Fatal("the job did not start")
}

func (l *lab) load(path string) sound.Clip {
	l.t.Helper()
	c, err := sound.Load(path, time.Hour)
	if err != nil {
		l.t.Fatal(err)
	}
	return c
}

// workFiles lists what is left in a clip's hidden folder.
func (l *lab) workFiles(id string) []string {
	entries, err := os.ReadDir(filepath.Dir(l.lib.SectionFile(id, 0)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		l.t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}
