package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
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
}

func TestPresetsFollowTheNameOfAVoice(t *testing.T) {
	a, _ := newTestApp(t)
	path := filepath.Join(t.TempDir(), "me.wav")
	saveWAV(t, path, sound.Clip{PCM: talk(12, 24000), SampleRate: 24000})
	take, err := a.Voices.AddRecording(path)
	if err != nil {
		t.Fatal(err)
	}
	v, err := a.Voices.Create(core.NewVoice{Take: take.ID, Name: "Zoë", Language: "en", Agreed: true})
	if err != nil {
		t.Fatal(err)
	}
	names := func() (out []string) {
		all, err := a.Presets.List()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range all.List {
			out = append(out, p.VoiceName)
		}
		return out
	}
	own := core.Setup{Model: "pocket", Variant: "light", Language: "en", Clone: v.ID, Seed: -1}
	other := core.Setup{Model: "pocket", Variant: "light", Language: "en", Voice: "vera", Seed: -1}
	gone := own
	gone.Model = "gone"
	for name, setup := range map[string]core.Setup{"1": own, "2": other, "3": gone} {
		if _, err := a.Presets.Save(t.Context(), core.Preset{Name: name, VoiceName: "Zoë", Setup: setup}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.Voices.Rename(v.ID, "Vera"); err != nil {
		t.Fatal(err)
	}
	if got := names(); !slices.Equal(got, []string{"Vera (my voice)", "Vera", "Vera"}) {
		t.Error(got)
	}
	if err := a.Voices.Delete(v.ID); err != nil {
		t.Fatal(err)
	}
	if got := names(); got[0] != "Vera (my voice)" {
		t.Error("after the voice was deleted:", got)
	}
}
