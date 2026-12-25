package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// SettingsService reads and changes the settings. They take effect with the
// next clip; nothing needs a restart.
type SettingsService struct{ a *App }

// Get returns the settings.
func (s *SettingsService) Get() (core.Settings, error) { return s.a.store.Settings(), nil }

// Save stores the settings and returns what was saved. Folders and accepted
// terms have their own calls and stay as they are.
func (s *SettingsService) Save(v core.Settings) (core.Settings, error) {
	return s.a.store.UpdateSettings(func(now *core.Settings) {
		v.ModelsDir, v.HistoryDir, v.AcceptedTerms = now.ModelsDir, now.HistoryDir, now.AcceptedTerms
		*now = v
	})
}

// UIState is a JSON text owned by the screen: draft, last model, per-model choices.
func (s *SettingsService) UIState() (string, error) { return s.a.store.UIState() }

// SaveUIState stores that text.
func (s *SettingsService) SaveUIState(v string) error { return s.a.store.SaveUIState(v) }

// ChooseHistoryFolder asks for a folder, applies it and returns the new
// settings. Clips in the old folder stay there.
func (s *SettingsService) ChooseHistoryFolder() (core.Settings, error) {
	lib := s.a.library
	old := lib.Dir()
	dir, err := s.a.shell.PickFolder("Choose a folder for your clips", old)
	if err != nil || dir == "" || dir == old {
		return s.a.store.Settings(), err
	}
	// Unloaded makes sure that no clip is being written.
	err = s.a.runner.Unloaded(s.a.ctx, func(context.Context) error {
		lib.SetDir(dir)
		err := lib.Ready()
		if err == nil {
			_, err = s.a.store.UpdateSettings(func(v *core.Settings) { v.HistoryDir = dir })
		}
		if err != nil {
			lib.SetDir(old)
		}
		return err
	})
	if err == nil {
		s.a.shell.Emit(EventHistory, "")
	}
	return s.a.store.Settings(), err
}

// ChooseModelsFolder does the same for the models, which can be moved along.
func (s *SettingsService) ChooseModelsFolder(move bool) (core.Settings, error) {
	a := s.a
	if a.downloads.Busy("") {
		return a.store.Settings(), core.Userf(nil, "A model is being downloaded. Wait until it is finished, or cancel it, and try again.")
	}
	dir, err := a.shell.PickFolder("Choose a folder for the models", a.catalog.ModelsDir())
	if err != nil || dir == "" || dir == a.catalog.ModelsDir() {
		return a.store.Settings(), err
	}
	if !a.moving.CompareAndSwap(false, true) {
		return a.store.Settings(), errMoving
	}
	defer a.moving.Store(false)
	err = a.runner.Unloaded(a.ctx, func(ctx context.Context) error { return a.useModelsFolder(ctx, dir, move) })
	if err != nil {
		return a.store.Settings(), err
	}
	a.modelChanged("")
	a.background(a.checkFiles)
	return a.store.Settings(), nil
}

// MoveProgress is the payload of the "models:moving" event, in bytes.
type MoveProgress struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// moveProgress returns a function that reports to the screen at a steady pace.
func (a *App) moveProgress() func(done, total int64) {
	const every = 200 * time.Millisecond
	var last time.Time
	return func(done, total int64) {
		if now := time.Now(); now.Sub(last) >= every {
			last = now
			a.shell.Emit(EventMoving, MoveProgress{done, total})
		}
	}
}

func (a *App) useModelsFolder(ctx context.Context, dir string, move bool) error {
	save := func() error {
		_, err := a.store.UpdateSettings(func(v *core.Settings) { v.ModelsDir = dir })
		return err
	}
	if !move {
		if err := save(); err != nil {
			return err
		}
		a.catalog.SetModelsDir(dir)
		return nil
	}
	left, err := a.catalog.MoveTo(ctx, dir, a.moveProgress(), save)
	if len(left) > 0 {
		slog.Warn("old model files could not be deleted", "files", left)
	}
	return err
}
