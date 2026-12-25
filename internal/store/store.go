// Package store owns the app's data folder: where it is, the settings, and
// small JSON files that must survive a crash or a full disk.
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// maxUIState is far more than any draft text needs.
const maxUIState = 32 << 20

// Bitrates lists the MP3 bitrates in kbps that can be chosen.
var Bitrates = []int{64, 96, 128, 160, 192, 256, 320}

// Store is the data folder. It is safe for concurrent use.
type Store struct {
	dir string

	mu       sync.Mutex
	settings core.Settings
	history  string // default history folder
}

// Open finds or creates the data folder and loads the settings. override comes
// from the command line and may be empty. Damaged files do not stop it; they are
// described in warnings.
func Open(override string) (s *Store, warnings []error, err error) {
	dir, err := resolveDataDir(override)
	if err != nil {
		return nil, nil, core.Userf(err, "Could not find a folder for the app's data. Start the app with -data and a folder of your choice.")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, core.Userf(err, "Could not create the app's data folder %s.", dir)
	}
	s = &Store{dir: dir}
	if s.history, err = DefaultHistoryDir(); err != nil {
		s.history = filepath.Join(dir, "history")
	}
	if warnings, err = s.load(); err != nil {
		return nil, warnings, err
	}
	return s, warnings, nil
}

func (s *Store) load() (warnings []error, err error) {
	s.settings = s.defaults()
	err = ReadJSON(s.settingsFile(), &s.settings)
	s.settings = s.normalise(s.settings)
	var damaged *DamagedError
	switch {
	case err == nil:
		return nil, nil
	case errors.As(err, &damaged):
		warnings = append(warnings, damaged)
	case !errors.Is(err, fs.ErrNotExist):
		return nil, core.Userf(err, "Could not read the settings in %s.", s.dir)
	}
	// Written at once, so that the history folder stays the same if the user's
	// Music folder appears or disappears later.
	if err := s.write(s.settings); err != nil {
		return warnings, SaveError(err, "the settings", s.dir)
	}
	return warnings, nil
}

// Dir returns the data folder.
func (s *Store) Dir() string { return s.dir }

// Path returns a path inside the data folder.
func (s *Store) Path(elem ...string) string {
	return filepath.Join(append([]string{s.dir}, elem...)...)
}

// CatalogDir is where people put their own model descriptions.
func (s *Store) CatalogDir() string { return s.Path("catalog") }

func (s *Store) settingsFile() string { return s.Path("settings.json") }
func (s *Store) uiStateFile() string  { return s.Path("ui-state.json") }

func (s *Store) defaults() core.Settings {
	return core.Settings{
		Theme:          "auto",
		ModelsDir:      s.Path("models"),
		HistoryDir:     s.history,
		Format:         "mp3",
		MP3Bitrate:     128,
		Tidy:           true,
		Autoplay:       true,
		CheckUpdates:   true,
		KeepSections:   true,
		Pronunciations: []core.Pronunciation{},
		AcceptedTerms:  []string{},
	}
}

// Settings returns a copy of the current settings.
func (s *Store) Settings() core.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.settings)
}

// SaveSettings replaces the settings. Values that make no sense become the
// default; the result shows what was saved.
func (s *Store) SaveSettings(v core.Settings) (core.Settings, error) {
	return s.UpdateSettings(func(old *core.Settings) { *old = v })
}

// UpdateSettings changes some settings without losing changes made elsewhere at
// the same time.
func (s *Store) UpdateSettings(change func(*core.Settings)) (core.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := clone(s.settings)
	change(&v)
	v = s.normalise(clone(v))
	if err := s.write(v); err != nil {
		return clone(s.settings), SaveError(err, "the settings", s.dir)
	}
	s.settings = v
	return clone(v), nil
}

// write leaves the standard models folder blank, so that a no-install copy still
// works after its folder was moved.
func (s *Store) write(v core.Settings) error {
	if v.ModelsDir == s.Path("models") {
		v.ModelsDir = ""
	}
	return WriteJSON(s.settingsFile(), v)
}

func (s *Store) normalise(v core.Settings) core.Settings {
	def := s.defaults()
	if !slices.Contains([]string{"auto", "light", "dark"}, v.Theme) {
		v.Theme = def.Theme
	}
	if v.Format != "mp3" && v.Format != "wav" {
		v.Format = def.Format
	}
	if !slices.Contains(Bitrates, v.MP3Bitrate) {
		v.MP3Bitrate = def.MP3Bitrate
	}
	v.Threads = min(max(v.Threads, 0), 64)
	v.ModelsDir = folderOr(v.ModelsDir, def.ModelsDir)
	v.HistoryDir = folderOr(v.HistoryDir, def.HistoryDir)
	v.Pronunciations = slices.DeleteFunc(v.Pronunciations, func(p core.Pronunciation) bool {
		return strings.TrimSpace(p.Word) == ""
	})
	if v.Pronunciations == nil {
		v.Pronunciations = def.Pronunciations
	}
	if v.AcceptedTerms == nil {
		v.AcceptedTerms = def.AcceptedTerms
	}
	return v
}

func folderOr(dir, def string) string {
	if !filepath.IsAbs(dir) {
		return def
	}
	return filepath.Clean(dir)
}

func clone(v core.Settings) core.Settings {
	v.Pronunciations = slices.Clone(v.Pronunciations)
	v.AcceptedTerms = slices.Clone(v.AcceptedTerms)
	return v
}

// UIState returns the JSON text the screen saved last, or "{}".
func (s *Store) UIState() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var v json.RawMessage
	err := ReadJSON(s.uiStateFile(), &v)
	var damaged *DamagedError
	if errors.As(err, &damaged) {
		slog.Warn("starting with a fresh screen", "reason", damaged)
		return "{}", nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return "{}", nil
	}
	if err != nil {
		return "{}", err
	}
	return string(v), nil
}

// SaveUIState stores a JSON text owned by the screen.
func (s *Store) SaveUIState(text string) error {
	if len(text) > maxUIState {
		return core.Userf(nil, "The text is too long to remember for next time.")
	}
	if !json.Valid([]byte(text)) {
		return errors.New("store: screen state is not valid JSON")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return SaveError(WriteFile(s.uiStateFile(), []byte(text)), "the state of the window", s.dir)
}
