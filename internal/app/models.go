package app

import (
	"context"
	"os"
	"slices"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/download"
	"github.com/ethanpil/teeter-totter/internal/store"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
	"github.com/ethanpil/teeter-totter/internal/text"
)

// downloadSpare is disk space that a download leaves alone.
const downloadSpare = 100 << 20

// ModelService lists, downloads and removes models.
type ModelService struct{ a *App }

// List returns every model with its fit, downloads and measurements.
func (s *ModelService) List() ([]core.ModelStatus, error) {
	specs := s.a.catalog.Models()
	out := make([]core.ModelStatus, 0, len(specs))
	for _, spec := range specs {
		st, err := s.status(spec, specs)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, nil
}

// Status returns one model as List does.
func (s *ModelService) Status(id string) (core.ModelStatus, error) {
	spec, err := s.a.catalog.Model(id)
	if err != nil {
		return core.ModelStatus{}, err
	}
	return s.status(spec, s.a.catalog.Models())
}

func (s *ModelService) status(spec *core.ModelSpec, all []*core.ModelSpec) (core.ModelStatus, error) {
	files, err := s.a.catalog.State(spec.ID)
	if err != nil {
		return core.ModelStatus{}, err
	}
	loaded, held := s.a.runner.Loaded()
	fits, best, err := s.a.fit.Model(spec, all, held)
	if err != nil {
		return core.ModelStatus{}, err
	}
	return core.ModelStatus{
		Spec: *spec, Fit: fits, BestVariant: best, Measured: s.a.fit.Measured(spec),
		Installed: files.Installed, DiskBytes: files.DiskBytes, Bundled: files.Bundled, Problem: files.Problem,
		TermsAccepted: s.termsAccepted(spec), Loaded: loaded == spec.ID, TagNames: text.TagNames(spec),
	}, nil
}

func (s *ModelService) termsAccepted(spec *core.ModelSpec) bool {
	return spec.Licence.Terms == "" || slices.Contains(s.a.store.Settings().AcceptedTerms, spec.ID)
}

// DownloadPlan says what a choice still needs.
type DownloadPlan struct {
	Bytes     int64 `json:"bytes"` // still to download
	Files     int   `json:"files"`
	FreeBytes int64 `json:"freeBytes"`
	Fits      bool  `json:"fits"`
	Ready     bool  `json:"ready"` // nothing missing
}

// Plan adds up what is missing for a choice.
func (s *ModelService) Plan(model string, c core.Choice) (DownloadPlan, error) {
	need, err := s.a.catalog.Plan(s.a.ctx, model, c)
	if err != nil {
		return DownloadPlan{}, err
	}
	dir := s.a.catalog.ModelsDir()
	free, err := sysinfo.FreeDisk(dir)
	if err != nil {
		return DownloadPlan{}, core.Userf(err, "The models folder %s cannot be reached. If it is on a removable drive, connect the drive and try again.", dir)
	}
	return DownloadPlan{
		Bytes: need.Bytes, Files: need.Files, Ready: need.Files == 0,
		FreeBytes: int64(free), Fits: need.Bytes+downloadSpare <= int64(free),
	}, nil
}

// Download starts in the background; watch the "download" event.
func (s *ModelService) Download(model string, c core.Choice) error {
	spec, err := s.a.catalog.Model(model)
	if err != nil {
		return err
	}
	if !s.termsAccepted(spec) {
		return core.Userf(nil, "Read and accept the terms of %s before downloading it.", spec.Name)
	}
	job, err := s.a.catalog.Job(model, c)
	if err != nil {
		return err
	}
	return s.a.startDownload(job)
}

var (
	errMoving      = core.Userf(nil, "The models folder is being changed. Try again in a moment.")
	errDownloading = core.Userf(nil, "A model is being downloaded. Wait until it is finished, or cancel it, and try again.")
)

func (a *App) startDownload(job download.Job) error {
	a.modelsMu.Lock()
	defer a.modelsMu.Unlock()
	if a.moving {
		return errMoving
	}
	return a.downloads.Start(job)
}

// beginMove keeps downloads from starting until endMove. It refuses while one is
// running.
func (a *App) beginMove() error {
	a.modelsMu.Lock()
	defer a.modelsMu.Unlock()
	if a.moving {
		return errMoving
	}
	if a.downloads.Busy("") {
		return errDownloading
	}
	a.moving = true
	return nil
}

func (a *App) endMove() {
	a.modelsMu.Lock()
	defer a.modelsMu.Unlock()
	a.moving = false
}

// CancelDownload stops all downloads of a model. What has arrived is used when
// it is started again.
func (s *ModelService) CancelDownload(model string) error {
	s.a.downloads.Cancel(model)
	return nil
}

// AcceptTerms remembers that the person agreed to a model's terms.
func (s *ModelService) AcceptTerms(model string) error {
	spec, err := s.a.catalog.Model(model)
	if err != nil || s.termsAccepted(spec) {
		return err
	}
	_, err = s.a.store.UpdateSettings(func(v *core.Settings) { v.AcceptedTerms = append(v.AcceptedTerms, model) })
	return err
}

// Remove deletes downloaded files. An empty choice removes the whole model;
// otherwise only files no other installed choice needs.
func (s *ModelService) Remove(model string, c core.Choice) error {
	defer s.a.modelChanged(model)
	return s.a.runner.Unloaded(s.a.ctx, func(context.Context) error {
		s.a.modelsMu.Lock() // a new download has to wait
		defer s.a.modelsMu.Unlock()
		s.a.downloads.Cancel(model)
		return s.a.catalog.Remove(model, c)
	})
}

// Measure runs the built-in speed and memory test.
func (s *ModelService) Measure(ctx context.Context, model string, c core.Choice) (core.Measurement, error) {
	return s.a.runner.Measure(ctx, model, c)
}

// Reload rereads the user's catalog folder and reports files that were refused.
func (s *ModelService) Reload() ([]string, error) {
	refused, err := s.a.catalog.Reload()
	if err != nil {
		return nil, err
	}
	s.a.modelChanged("")
	s.a.background(s.a.checkFiles)
	return append([]string{}, refused...), nil
}

// OpenCatalogFolder shows the folder for the user's own model descriptions.
func (s *ModelService) OpenCatalogFolder() error {
	dir := s.a.store.CatalogDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return store.SaveError(err, "model descriptions", dir)
	}
	return s.a.shell.OpenFolder(dir)
}
