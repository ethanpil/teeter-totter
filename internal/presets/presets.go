// Package presets keeps setups under a name. Each one is a file of its own,
// presets/<id>.json, so that damage to one loses nothing else.
package presets

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
	"github.com/ethanpil/teeter-totter/internal/voices"
)

const (
	extension = ".json"
	maxName   = 60 // characters
)

// ErrNoPreset is the cause of the error for a preset that is not there.
var ErrNoPreset = errors.New("presets: no such preset")

var validID = regexp.MustCompile(`^[a-z0-9]{1,64}$`)

// Shelf holds all presets. It is safe for concurrent use.
type Shelf struct {
	mu  sync.Mutex // held while a file is read or changed
	dir string
}

// Open uses a folder, which need not exist yet.
func Open(dir string) *Shelf { return &Shelf{dir: dir} }

func (s *Shelf) Dir() string { return s.dir }

func (s *Shelf) file(id string) string { return filepath.Join(s.dir, id+extension) }

// List returns all presets by name. Files that cannot be read stay where they
// are, for whoever wants to repair them, and are named every time.
func (s *Shelf) List() (core.Presets, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list()
}

func (s *Shelf) list() (core.Presets, error) {
	out := core.Presets{List: []core.Preset{}, Damaged: []string{}}
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) && !store.IsFile(s.dir) {
		return out, nil
	}
	if err != nil {
		return out, core.Userf(err, "The folder %s with your presets cannot be opened.", s.dir)
	}
	for _, e := range entries {
		id, isPreset := strings.CutSuffix(e.Name(), extension)
		if !isPreset || !validID.MatchString(id) {
			continue
		}
		p, err := s.read(id)
		switch {
		case errors.Is(err, fs.ErrNotExist): // deleted just now
		case err != nil:
			slog.Warn("preset cannot be read", "id", id, "error", err)
			out.Damaged = append(out.Damaged, id)
		default:
			out.List = append(out.List, p)
		}
	}
	slices.SortFunc(out.List, func(a, b core.Preset) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out, nil
}

func (s *Shelf) read(id string) (core.Preset, error) {
	var p core.Preset
	b, err := os.ReadFile(s.file(id))
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(store.TrimBOM(b), &p); err != nil {
		return p, err
	}
	if p.Name == "" || p.Setup.Model == "" {
		return p, errors.New("presets: no name or no model")
	}
	p.ID = id
	return p, nil
}

// Save keeps a new preset when p has no id, and else replaces the one with that
// id: its name, its setup or both.
func (s *Shelf) Save(p core.Preset) (core.Preset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.Setup.Model == "" {
		return p, core.Userf(nil, "Choose a model first.")
	}
	if voices.IsTake(p.Setup.Clone) { // it will not stay
		return p, core.Userf(nil, "Save this recording as a voice first.")
	}
	all, err := s.list()
	if err != nil {
		return p, err
	}
	if p.Name, err = freeName(p.Name, p.ID, all.List); err != nil {
		return p, err
	}
	p.Changed = time.Now().UnixMilli()
	if p.ID == "" {
		p.ID, p.Created = strings.ToLower(rand.Text()), p.Changed
	} else {
		at := slices.IndexFunc(all.List, func(old core.Preset) bool { return old.ID == p.ID })
		if at < 0 {
			return p, noPreset(p.ID)
		}
		p.Created = all.List[at].Created
	}
	return p, store.SaveError(store.WriteJSON(s.file(p.ID), p), s.dir)
}

func noPreset(id string) error {
	return core.Userf(fmt.Errorf("%w: %q", ErrNoPreset, id), "This preset is no longer there.")
}

// freeName cleans a typed name and refuses one that another preset has.
func freeName(typed, id string, all []core.Preset) (string, error) {
	name := store.CleanTitle(typed)
	if name == "" {
		return "", core.Userf(nil, "Type a name for the preset.")
	}
	if utf8.RuneCountInString(name) > maxName {
		return "", core.Userf(nil, "This name is too long. Use %d characters at most.", maxName)
	}
	if slices.ContainsFunc(all, func(p core.Preset) bool { return p.ID != id && strings.EqualFold(store.CleanTitle(p.Name), name) }) {
		return "", core.Userf(nil, "You already have a preset called %s. Choose another name.", name)
	}
	return name, nil
}

// Delete removes a preset, or a damaged file, for good. One that somebody has
// deleted already is no problem.
func (s *Shelf) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validID.MatchString(id) {
		return noPreset(id)
	}
	err := os.Remove(s.file(id))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return core.Userf(err, "The preset could not be deleted. Close other programs that use it and try again.")
	}
	return nil
}
