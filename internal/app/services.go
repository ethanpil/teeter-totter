// Package app is the thin layer between the screen and the engine room. Every
// exported method of a service becomes a TypeScript function.
package app

import (
	"context"
	"errors"

	"github.com/ethanpil/teeter-totter/internal/core"
)

var errNotReady = errors.New("not built yet")

// Events sent to the screen, with their payload types:
//
//	"job"       core.JobUpdate       progress of one clip
//	"download"  core.DownloadUpdate
//	"models"    string               something about this model changed; reload its status ("" = all)
//	"history"   string               clip added, changed or removed (id)
//	"machine"   core.Machine         memory or processor changed since last time
//	"system:dark" bool, "files:dropped" FilesDropped
//
// Stream "levels": Float32 pairs [position seconds, peak 0..1] while sound plays live.

// ---- models ----------------------------------------------------------------

type ModelService struct{ a *App }

// List returns every model with its fit, downloads and measurements.
func (s *ModelService) List() ([]core.ModelStatus, error) { return nil, errNotReady }
func (s *ModelService) Status(id string) (core.ModelStatus, error) {
	return core.ModelStatus{}, errNotReady
}

type DownloadPlan struct {
	Bytes     int64 `json:"bytes"` // still to download
	Files     int   `json:"files"`
	FreeBytes int64 `json:"freeBytes"`
	Fits      bool  `json:"fits"`
	Ready     bool  `json:"ready"` // nothing missing
}

func (s *ModelService) Plan(model string, c core.Choice) (DownloadPlan, error) {
	return DownloadPlan{}, errNotReady
}

// Download starts in the background; watch the "download" event.
func (s *ModelService) Download(model string, c core.Choice) error { return errNotReady }
func (s *ModelService) CancelDownload(model string) error          { return errNotReady }
func (s *ModelService) AcceptTerms(model string) error             { return errNotReady }

// Remove deletes downloaded files. An empty choice removes the whole model;
// otherwise only files no other installed choice needs.
func (s *ModelService) Remove(model string, c core.Choice) error { return errNotReady }

// Measure runs the built-in speed and memory test.
func (s *ModelService) Measure(ctx context.Context, model string, c core.Choice) (core.Measurement, error) {
	return core.Measurement{}, errNotReady
}

// Reload rereads the user's catalog folder and reports files that were refused.
func (s *ModelService) Reload() ([]string, error) { return nil, errNotReady }
func (s *ModelService) OpenCatalogFolder() error  { return errNotReady }

// ---- speech ----------------------------------------------------------------

type SynthService struct{ a *App }

func (s *SynthService) Check(r core.SynthRequest) (core.CheckResult, error) {
	return core.CheckResult{}, errNotReady
}

// Generate queues one clip and returns the job id.
func (s *SynthService) Generate(r core.SynthRequest) (string, error) { return "", errNotReady }
func (s *SynthService) Cancel(job string) error                      { return errNotReady }

// Redo makes one section of a clip again with a new seed (or its old one).
func (s *SynthService) Redo(clip string, section int, newSeed bool) (string, error) {
	return "", errNotReady
}
func (s *SynthService) Unload() error { return errNotReady }

// Live playback of the clip being made.
func (s *SynthService) PauseLive(paused bool) error { return errNotReady }
func (s *SynthService) StopLive() error             { return errNotReady }
func (s *SynthService) SetVolume(v float64) error   { return errNotReady }

// ---- history ---------------------------------------------------------------

type HistoryService struct{ a *App }

type HistoryInfo struct {
	Folder    string `json:"folder"`
	Bytes     int64  `json:"bytes"`
	Clips     int    `json:"clips"`
	FreeBytes int64  `json:"freeBytes"`
}

func (s *HistoryService) List() ([]core.Clip, error)                { return nil, errNotReady }
func (s *HistoryService) Info() (HistoryInfo, error)                { return HistoryInfo{}, errNotReady }
func (s *HistoryService) Get(id string) (core.Clip, error)          { return core.Clip{}, errNotReady }
func (s *HistoryService) Rename(id, name string) (core.Clip, error) { return core.Clip{}, errNotReady }
func (s *HistoryService) Delete(ids []string) error                 { return errNotReady }

// SaveCopy asks where to put a copy. "" means the user closed the dialog.
func (s *HistoryService) SaveCopy(id string) (string, error) { return "", errNotReady }
func (s *HistoryService) ShowInFolder(id string) error       { return errNotReady }
func (s *HistoryService) OpenFolder() error                  { return errNotReady }

// ---- settings and computer -------------------------------------------------

type SettingsService struct{ a *App }

func (s *SettingsService) Get() (core.Settings, error)                 { return core.Settings{}, errNotReady }
func (s *SettingsService) Save(v core.Settings) (core.Settings, error) { return v, errNotReady }

// UIState is a JSON text owned by the screen: draft, last model, per-model choices.
func (s *SettingsService) UIState() (string, error)   { return "", errNotReady }
func (s *SettingsService) SaveUIState(v string) error { return errNotReady }

// ChooseHistoryFolder and ChooseModelsFolder ask, apply and return the new
// settings. Models can be moved along; history stays where it is.
func (s *SettingsService) ChooseHistoryFolder() (core.Settings, error) {
	return core.Settings{}, errNotReady
}
func (s *SettingsService) ChooseModelsFolder(move bool) (core.Settings, error) {
	return core.Settings{}, errNotReady
}

type SystemService struct{ a *App }

type AppInfo struct {
	Version string `json:"version"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	Dark    bool   `json:"dark"`
	Server  bool   `json:"server"` // running in a browser for tests
	DataDir string `json:"dataDir"`
}

func (s *SystemService) Info() AppInfo                  { return AppInfo{} }
func (s *SystemService) Machine() (core.Machine, error) { return core.Machine{}, errNotReady }

// Recheck reads memory and processor again and forgets measurements made on
// different hardware.
func (s *SystemService) Recheck() (core.Machine, error) { return core.Machine{}, errNotReady }

type TextFile struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// OpenText shows the open dialog; nil means it was closed. Markdown symbols are removed.
func (s *SystemService) OpenText() (*TextFile, error)            { return nil, errNotReady }
func (s *SystemService) ReadText(path string) (*TextFile, error) { return nil, errNotReady }
func (s *SystemService) OpenLink(url string) error               { return errNotReady }

type Update struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
	URL       string `json:"url"`
	Notes     string `json:"notes"`
}

func (s *SystemService) CheckUpdate(ctx context.Context) (Update, error) {
	return Update{}, errNotReady
}

// Licences returns the texts of everything shipped with the app.
func (s *SystemService) Licences() (string, error) { return "", errNotReady }

type FilesDropped struct {
	Files  []string `json:"files"`
	Target string   `json:"target"`
}

// App ties the parts together. Its fields are filled in by New.
type App struct{}
