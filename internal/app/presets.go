package app

import (
	"context"
	"log/slog"
	"os"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
	"github.com/ethanpil/teeter-totter/internal/synth"
)

// PresetService keeps setups under a name.
type PresetService struct{ a *App }

// List returns all presets by name, and the files that cannot be read.
func (s *PresetService) List() (core.Presets, error) { return s.a.presets.List() }

// Save keeps a new preset when p.ID is "", and else replaces the one with that id.
func (s *PresetService) Save(ctx context.Context, p core.Preset) (core.Preset, error) {
	look, err := s.a.runner.Outlook(ctx, p.Setup.Request())
	if err != nil {
		return p, err
	}
	if look.ModelName != "" { // else the names of before are all there is
		p.ModelName = look.ModelName
	}
	if look.VoiceName != "" {
		p.VoiceName = look.VoiceName
	}
	return s.a.presets.Save(p)
}

// renameInPresets has the presets call a cloned voice by its new name, which they
// still show when the voice is gone. The voice has its name already, so a failure
// is only logged.
func (a *App) renameInPresets(v core.ClonedVoice) {
	all, err := a.presets.List()
	if err != nil {
		slog.Warn("presets keep the old name of a voice", "error", err)
	}
	for _, p := range all.List {
		if p.Setup.Clone != v.ID {
			continue
		}
		p.VoiceName = v.Name
		if spec, err := a.catalog.Model(p.Setup.Model); err == nil { // else the model is gone
			p.VoiceName = synth.OwnName(spec, v.Name)
		}
		if _, err := a.presets.Save(p); err != nil {
			slog.Warn("preset keeps the old name of a voice", "id", p.ID, "error", err)
		}
	}
}

// Delete removes a preset, or a damaged file, for good.
func (s *PresetService) Delete(id string) error { return s.a.presets.Delete(id) }

// OpenFolder opens the folder with the presets in the file manager.
func (s *PresetService) OpenFolder() error {
	dir := s.a.presets.Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return store.SaveError(err, dir)
	}
	return s.a.shell.OpenFolder(dir)
}
