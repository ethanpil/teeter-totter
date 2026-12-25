package app

import (
	"path/filepath"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// TestPresets saves, changes and loses a preset, as the screen does.
func TestPresets(t *testing.T) {
	a, shell := newTestApp(t)
	made, err := a.Presets.Save(t.Context(), core.Preset{Name: "Mine", ModelName: "wrong", Setup: core.Setup{
		Model: "strict", Variant: "standard", Language: "en-US", Voice: "v", Seed: -1,
	}})
	if err != nil || made.ModelName != "Strict" || made.VoiceName != "V" {
		t.Fatalf("%+v %v", made, err)
	}

	// The model is gone: the names stay, and the preset can still be renamed.
	made.Name, made.Setup.Model = "Yours", "gone"
	made, err = a.Presets.Save(t.Context(), made)
	if err != nil || made.ModelName != "Strict" || made.VoiceName != "V" {
		t.Fatalf("%+v %v", made, err)
	}
	look, err := a.Synth.Outlook(t.Context(), made.Setup.Request())
	if err != nil || look.Trouble != core.TroubleModel || look.Problem == "" {
		t.Errorf("%+v %v", look, err)
	}

	if err := a.Presets.OpenFolder(); err != nil || filepath.Base(shell.opened) != "presets" {
		t.Error(shell.opened, err)
	}
	write(t, filepath.Join(shell.opened, made.ID+".json"), "{")
	if all, err := a.Presets.List(); err != nil || len(all.List) != 0 || len(all.Damaged) != 1 {
		t.Errorf("%+v %v", all, err)
	}
	if err := a.Presets.Delete(made.ID); err != nil {
		t.Error(err)
	}
	wantUserError(t, a.Presets.Delete(made.ID), "no longer there")
}
