// Package app is the thin layer between the screen and the engine room. Every
// exported method of a service becomes a TypeScript function.
package app

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	builtin "github.com/ethanpil/teeter-totter/catalog"
	"github.com/ethanpil/teeter-totter/internal/bundle"
	"github.com/ethanpil/teeter-totter/internal/catalog"
	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/download"
	"github.com/ethanpil/teeter-totter/internal/espeak"
	"github.com/ethanpil/teeter-totter/internal/fit"
	"github.com/ethanpil/teeter-totter/internal/library"
	"github.com/ethanpil/teeter-totter/internal/ort"
	"github.com/ethanpil/teeter-totter/internal/presets"
	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/store"
	"github.com/ethanpil/teeter-totter/internal/synth"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
	"github.com/ethanpil/teeter-totter/internal/voices"
)

// Events sent to the screen, with their payload types:
//
//	"job"       core.JobUpdate       progress of one clip
//	"download"  core.DownloadUpdate
//	"models"    string               something about this model changed; reload its status ("" = all)
//	"history"   string               clip changed or removed (id; "" = all). New clips come with "job".
//	"models:moving" MoveProgress     while the models folder is moved
//	"voices"    string               cloned voice made, renamed or deleted (id), or "": there is a new take
//	"recording" core.RecordingUpdate while the microphone is on, and once when it was switched off
//	"machine"   core.Machine         memory or processor changed since last time
//	"system:dark" bool, "files:dropped" FilesDropped
//
// Stream "levels": Float32 pairs [position seconds, peak 0..1] while sound plays live.
const (
	EventJob       = "job"
	EventDownload  = "download"
	EventModels    = "models"
	EventMoving    = "models:moving"
	EventHistory   = "history"
	EventVoices    = "voices"
	EventRecording = "recording"
	EventMachine   = "machine"
	EventDark      = "system:dark"
	EventDropped   = "files:dropped"
)

// Shell is what the window system does for the services. In the methods that
// ask for a path, "" with a nil error means that the dialog was closed.
type Shell interface {
	Emit(event string, data any)
	OpenFile(title, filter, pattern string) (string, error)
	SaveFile(title, suggested, filter, pattern string) (string, error)
	PickFolder(title, start string) (string, error)
	ShowInFolder(path string) error // selects the file
	OpenFolder(path string) error
	OpenURL(url string) error
	Dark() bool
	Server() bool // runs in a browser for tests
}

// Options for New.
type Options struct {
	Store   *store.Store
	Shell   Shell
	Version string                       // "0.1.0-beta.1", or "dev"
	Machine func() (core.Machine, error) // reads this computer; sysinfo.Machine, except in tests
}

// App ties the parts together.
type App struct {
	Models   *ModelService
	Synth    *SynthService
	History  *HistoryService
	Voices   *VoiceService
	Presets  *PresetService
	Settings *SettingsService
	System   *SystemService

	shell   Shell
	version string
	samples string // folder with tag samples, or ""
	rescued int    // unfinished clips of the last run that are now in the history

	store     *store.Store
	catalog   *catalog.Catalog
	downloads *download.Manager
	fit       *fit.Checker
	library   *library.Library
	voices    *voices.Shelf
	presets   *presets.Shelf
	booth     *voices.Booth
	previews  *previews
	runner    *synth.Runner
	updates   *updateCheck

	ctx      context.Context // ends when the app closes
	cancel   context.CancelFunc
	work     sync.WaitGroup // background checks
	announce sync.Once

	modelsMu sync.Mutex // held to start a download or a move, and to delete models
	moving   bool       // the models folder is being changed

	soundMu sync.Mutex
	sound   *sound.System // opened when first needed
	micOn   atomic.Bool   // nothing may be played now
}

// New opens the catalog, the history and everything else. Call Close at the end.
func New(o Options) (*App, error) {
	a := &App{shell: o.Shell, version: o.Version, store: o.Store}
	a.Models, a.Synth, a.History, a.Voices = &ModelService{a}, &SynthService{a}, &HistoryService{a}, &VoiceService{a}
	a.Presets, a.Settings, a.System = &PresetService{a}, &SettingsService{a}, &SystemService{a}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.samples = bundled("samples")
	a.updates = newUpdateCheck(o.Store.Path("update.json"), o.Version)

	settings := o.Store.Settings()
	var err error
	if a.fit, err = fit.Open(o.Store.Path("computer.json"), o.Machine); err != nil {
		return nil, err
	}
	var refused []string
	a.catalog, refused, err = catalog.Open(a.ctx, catalog.Options{
		Builtin: builtin.FS, UserDir: o.Store.CatalogDir(), ModelsDir: settings.ModelsDir,
		BundledDir: bundled("models"), RecordFile: o.Store.Path("verified.json"), FreeDisk: sysinfo.FreeDisk,
	})
	if err != nil {
		return nil, err
	}
	for _, why := range refused {
		slog.Warn("model description refused", "reason", why)
	}
	a.library = library.Open(settings.HistoryDir)
	a.voices = voices.Open(o.Store.Path("voices"), o.Store.Path("takes"))
	a.presets = presets.Open(o.Store.Path("presets"))
	a.booth = voices.NewBooth(a.voices, a.openMicrophone, a.recordingChanged)
	a.previews = &previews{dir: o.Store.Path("previews")}
	a.previews.clear()
	a.downloads = download.New(func(u core.DownloadUpdate) { a.shell.Emit(EventDownload, u) }, sysinfo.FreeDisk)
	a.runner = synth.New(synth.Options{
		Catalog: a.catalog, Library: a.library, Fit: a.fit,
		Settings: o.Store.Settings, FreeDisk: sysinfo.FreeDisk,
		Prepare: prepareNative, DataDir: filepath.Dir(bundled(espeak.DataName)), Owner: o.Store.Owner(), OpenPlayer: a.openPlayer,
		Clone:  a.voices.Clone,
		Notify: a.jobChanged, ModelChanged: a.modelChanged,
	})
	a.rescued = a.runner.Rescue()
	a.background(a.checkFiles)
	return a, nil
}

// bundled returns a file that ships with the app, or "" when this copy has none.
func bundled(name string) string {
	path, err := bundle.Data(name)
	if err != nil {
		slog.Info("not in this copy of the app", "file", name, "error", err)
		return ""
	}
	return path
}

// prepareNative starts the native libraries. Repeating it does nothing.
func prepareNative() error {
	if err := errors.Join(ort.Init(""), espeak.Init("")); err != nil {
		return core.Userf(err, "A part of Teeter Totter is missing or damaged. Install the app again.")
	}
	return nil
}

// Close stops all work. A clip that is being made is saved up to the last
// finished part, and a recording is kept as a take.
func (a *App) Close() {
	a.cancel()
	a.booth.Leave()
	a.runner.Close()
	a.previews.clear()
	a.downloads.Close()
	a.work.Wait()
	a.soundMu.Lock()
	defer a.soundMu.Unlock()
	if a.sound != nil {
		if err := a.sound.Close(); err != nil {
			slog.Warn("closing the sound system", "error", err)
		}
		a.sound = nil
	}
}

func (a *App) background(fn func(ctx context.Context)) {
	a.work.Go(func() { fn(a.ctx) })
}

// checkFiles verifies model files that were copied here by hand.
func (a *App) checkFiles(ctx context.Context) {
	if err := a.catalog.Refresh(ctx, a.modelChanged); err != nil && ctx.Err() == nil {
		slog.Warn("model files not checked", "error", err)
		return
	}
	slog.Info("model files checked") // the tests in e2e wait for it
}

// PageLoaded is called when a page starts. A recording that is still running
// belongs to the page before it, whose button is gone, so it ends and is kept
// as a take.
func (a *App) PageLoaded() {
	slog.Info("page loaded")
	if a.booth.Leave() {
		a.shell.Emit(EventVoices, "")
	}
}

func (a *App) modelChanged(id string) { a.shell.Emit(EventModels, id) }

func (a *App) jobChanged(u core.JobUpdate) {
	if u.Clip != nil {
		c := withURL(*u.Clip)
		u.Clip = &c
	}
	a.shell.Emit(EventJob, u)
}

func (a *App) soundSystem() (*sound.System, error) {
	a.soundMu.Lock()
	defer a.soundMu.Unlock()
	if a.sound == nil {
		system, err := sound.Open()
		if err != nil {
			return nil, core.Userf(err, "The sound system of this computer could not be used.")
		}
		a.sound = system
	}
	return a.sound, nil
}

// openPlayer opens the speakers.
func (a *App) openPlayer(sampleRate int) (synth.Player, error) {
	if a.micOn.Load() {
		return nil, core.Userf(nil, "Nothing is played while the microphone is on.")
	}
	system, err := a.soundSystem()
	if err != nil {
		return nil, err
	}
	player, err := system.NewPlayer(sound.PlayerOptions{SampleRate: sampleRate, KeepBehind: time.Second})
	if err != nil {
		return nil, err // not a nil *sound.Player inside the interface
	}
	return player, nil
}

// Level describes the live sound at this moment, for the "levels" stream. on is
// false when nothing is heard.
func (a *App) Level() (seconds, peak float64, on bool) { return a.runner.Level() }
