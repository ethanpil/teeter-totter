package presets

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func shelf(t *testing.T) *Shelf {
	t.Helper()
	return Open(filepath.Join(t.TempDir(), "réglages ✓", "presets"))
}

func preset(name string) core.Preset {
	return core.Preset{Name: name, ModelName: "Kokoro 82M", VoiceName: "Heart 60 %, Bella 40 %", Setup: core.Setup{
		Model: "kokoro", Variant: "fp32", Language: "en-US", Instruction: "Slowly",
		Blend:    []core.VoiceMix{{Voice: "af_heart", Weight: 60}, {Voice: "af_bella", Weight: 40}},
		Settings: map[string]float64{"speed": 1.15}, Seed: -1,
	}}
}

func save(t *testing.T, s *Shelf, p core.Preset) core.Preset {
	t.Helper()
	p, err := s.Save(p)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func list(t *testing.T, s *Shelf) core.Presets {
	t.Helper()
	all, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func names(all core.Presets) []string {
	var out []string
	for _, p := range all.List {
		out = append(out, p.Name)
	}
	return out
}

func wantMessage(t *testing.T, err error, part string) {
	t.Helper()
	var known *core.UserError
	if !errors.As(err, &known) || !strings.Contains(known.Message, part) {
		t.Errorf("want a message with %q, got %v", part, err)
	}
}

func TestSaveAndFindAgain(t *testing.T) {
	s := shelf(t)
	if all := list(t, s); len(all.List) != 0 || len(all.Damaged) != 0 {
		t.Errorf("%+v", all)
	}
	made := save(t, s, preset("  Bedtime \t stories\n"))
	if made.ID == "" || made.Name != "Bedtime stories" || made.Created == 0 || made.Changed != made.Created {
		t.Errorf("%+v", made)
	}
	save(t, s, preset("älteres"))
	save(t, s, preset("Angry: 100% / \"loud\""))
	after := Open(s.Dir()) // as after a restart
	all := list(t, after)
	if want := []string{"Angry: 100% / \"loud\"", "Bedtime stories", "älteres"}; !slices.Equal(names(all), want) {
		t.Error(names(all))
	}
	if !reflect.DeepEqual(all.List[1], made) {
		t.Errorf("%+v, want %+v", all.List[1], made)
	}
}

func TestChange(t *testing.T) {
	s := shelf(t)
	first := save(t, s, preset("One"))
	other := save(t, s, preset("Two"))

	first.Name = "ONE" // its own name in other letters
	first.Setup.Settings = map[string]float64{"speed": 0.8}
	created := first.Created
	first.Created = 5
	changed := save(t, s, first)
	if changed.Created != created || changed.ID != first.ID {
		t.Errorf("%+v", changed)
	}
	if all := list(t, s); len(all.List) != 2 || all.List[0].Name != "ONE" || all.List[0].Setup.Settings["speed"] != 0.8 {
		t.Errorf("%+v", all)
	}
	if err := s.Delete(other.ID); err != nil {
		t.Fatal(err)
	}
	_, err := s.Save(other)
	wantMessage(t, err, "no longer exists")
	if err := s.Delete(other.ID); err != nil {
		t.Error("deleted already:", err)
	}
	if got := names(list(t, s)); !slices.Equal(got, []string{"ONE"}) {
		t.Error(got)
	}
}

func TestSaveRefuses(t *testing.T) {
	s := shelf(t)
	save(t, s, preset("Märchen")) // the ä as one character
	for _, c := range []struct {
		name   string
		change func(*core.Preset)
		want   string
	}{
		{"no name", func(p *core.Preset) { p.Name = " \t" }, "Enter a name"},
		{"only control characters", func(p *core.Preset) { p.Name = "\x00\x07" }, "Enter a name"},
		{"long name", func(p *core.Preset) { p.Name = strings.Repeat("ä", maxName+1) }, "too long"},
		{"same name", func(p *core.Preset) { p.Name = "Märchen" }, "already exists"},
		{"other case", func(p *core.Preset) { p.Name = "MÄRCHEN" }, "already exists"},
		{"accent apart", func(p *core.Preset) { p.Name = "Ma\u0308rchen" }, "already exists"},
		{"no model", func(p *core.Preset) { p.Setup.Model = "" }, "Choose a model"},
		{"a take", func(p *core.Preset) { p.Setup.Clone = "take:abc" }, "as a voice first"},
		{"outside the folder", func(p *core.Preset) { p.ID = "../settings" }, "no longer exists"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := preset("New")
			c.change(&p)
			_, err := s.Save(p)
			wantMessage(t, err, c.want)
		})
	}
	wantMessage(t, s.Delete("../settings"), "no longer exists")
	if got := names(list(t, s)); len(got) != 1 {
		t.Error(got)
	}
}

func TestDamagedFileLosesOnlyItself(t *testing.T) {
	s := shelf(t)
	good, bad := save(t, s, preset("Good")), save(t, s, preset("Bad"))
	const half = `{"name": "Bad", "setup": {"mod`
	if err := os.WriteFile(s.file(bad.ID), []byte(half), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"empty.json": "", "nomodel.json": `{"name": "x"}`,
		".tmp-1234": "{", "notes.txt": "mine", "With Capitals.json": "{}", // not ours
	} {
		if err := os.WriteFile(filepath.Join(s.Dir(), name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // it is told every time
		all := list(t, s)
		if !slices.Equal(names(all), []string{"Good"}) || !slices.Contains(all.Damaged, bad.ID) || len(all.Damaged) != 3 {
			t.Fatalf("%+v", all)
		}
	}
	if b, err := os.ReadFile(s.file(bad.ID)); err != nil || string(b) != half {
		t.Error("the damaged file was changed", err)
	}
	if err := s.Delete(bad.ID); err != nil {
		t.Error(err)
	}
	if all := list(t, s); len(all.Damaged) != 2 || all.List[0].ID != good.ID {
		t.Errorf("%+v", all)
	}
}

// TestNotepad reads a file that somebody edited by hand on Windows.
func TestNotepad(t *testing.T) {
	s := shelf(t)
	p := save(t, s, preset("Mine"))
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.file(p.ID), append([]byte("\xef\xbb\xbf"), b...), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := names(list(t, s)); !slices.Equal(got, []string{"Mine"}) {
		t.Error(got)
	}
}

func TestSameNameAtTheSameTime(t *testing.T) {
	s := shelf(t)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if _, err := s.Save(preset("Same")); err != nil {
				wantMessage(t, err, "already exists")
			}
		})
	}
	all.Wait()
	if got := names(list(t, s)); !slices.Equal(got, []string{"Same"}) {
		t.Error(got)
	}
}

func TestFolderThatIsAFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "presets")
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Open(dir).Save(preset("Mine"))
	wantMessage(t, err, "Can't open")
}

// TestNoText makes sure that a preset cannot hold what somebody wrote.
func TestNoText(t *testing.T) {
	b, err := json.Marshal(preset("x"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"text"`) {
		t.Error(string(b))
	}
}
