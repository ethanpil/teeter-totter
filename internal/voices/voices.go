// Package voices keeps the cloned voices and the recordings that may become
// one. Everything is a plain folder:
//
//	voices/<id>/  recording.wav or .mp3 (never changed), voice.wav (what the
//	              models hear), voice.json, cache/ (for the engines)
//	takes/<id>/   the recording and take.json, and for previews plain/ and
//	              level/, each with voice.wav and cache/
//
// The JSON file is written last, so a folder without one is unfinished.
package voices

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
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/store"
)

const (
	voiceFile   = "voice.json"
	modelFile   = "voice.wav"
	cacheFolder = "cache"
	trash       = ".deleted-" // folders that could not be removed at once

	// MaxLength is the longest recording that can be opened.
	MaxLength = 5 * time.Minute
	maxName   = 60 // characters
)

// ErrNoVoice is the cause of the error for a voice or take that is not there.
var ErrNoVoice = errors.New("voices: no such voice")

// Shelf holds all voices and takes. It is safe for concurrent use.
type Shelf struct {
	mu            sync.Mutex // held while a folder is made, changed or removed
	voices, takes string
	skipped       map[string]bool // damaged folders that were reported
}

// Open uses two folders, which need not exist yet.
func Open(voices, takes string) *Shelf {
	clean(voices, append([]string{voiceFile, modelFile}, originals...))
	clean(takes, originals)
	return &Shelf{voices: voices, takes: takes, skipped: map[string]bool{}}
}

// clean removes what is left of deleted voices or takes: folders that were set
// aside, and those without any of the files in precious, where a model saved
// something too late.
func clean(dir string, precious []string) {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("deleted voices not looked for", "error", err)
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		empty := e.IsDir() && validID.MatchString(e.Name()) &&
			!slices.ContainsFunc(precious, func(name string) bool { return !gone(filepath.Join(path, name)) })
		if !empty && !strings.HasPrefix(e.Name(), trash) {
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			slog.Warn("deleted voice still on the disk", "error", err)
		}
	}
}

// gone is not the opposite of exists: a file that cannot be looked at may be there.
func gone(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist)
}

var (
	validID       = regexp.MustCompile(`^[a-z0-9]{1,64}$`)
	validLanguage = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
)

func newID() string { return strings.ToLower(rand.Text()) }

// folders lists the ids in dir. A missing folder is an empty one.
func folders(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, core.Userf(err, "The folder %s with your voices cannot be opened.", dir)
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() && validID.MatchString(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	return ids, nil
}

// List returns all voices by name. Folders that are damaged or half written are
// left out and reported in the log.
func (s *Shelf) List() ([]core.ClonedVoice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list()
}

func (s *Shelf) list() ([]core.ClonedVoice, error) {
	ids, err := folders(s.voices)
	out := []core.ClonedVoice{}
	for _, id := range ids {
		v, err := s.read(id)
		if err != nil {
			s.skip(id, err)
			continue
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b core.ClonedVoice) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out, err
}

// skip reports a damaged folder, once.
func (s *Shelf) skip(id string, err error) {
	if !s.skipped[id] {
		s.skipped[id] = true
		slog.Warn("recording skipped", "id", id, "error", err)
	}
}

func (s *Shelf) voice(id string) string { return filepath.Join(s.voices, id) }

func (s *Shelf) read(id string) (core.ClonedVoice, error) {
	var v core.ClonedVoice
	if err := readJSON(filepath.Join(s.voice(id), voiceFile), &v); err != nil {
		return v, err
	}
	if v.Name == "" {
		return v, errors.New("voices: a voice without a name")
	}
	v.ID = id
	_, noOriginal := original(s.voice(id))
	v.Missing = noOriginal != nil && !exists(filepath.Join(s.voice(id), modelFile))
	return v, nil
}

// readJSON does not move a damaged file aside, as store.ReadJSON does: the
// folder stays as it is for whoever wants to repair it.
func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(store.TrimBOM(b), v)
}

func (s *Shelf) find(id string) (core.ClonedVoice, error) {
	if !validID.MatchString(id) || !exists(filepath.Join(s.voice(id), voiceFile)) {
		return core.ClonedVoice{}, core.Userf(fmt.Errorf("%w: %q", ErrNoVoice, id), "This voice is no longer there. Choose another voice.")
	}
	v, err := s.read(id)
	if err != nil {
		return v, core.Userf(err, "This voice is damaged and cannot be used.")
	}
	return v, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Create makes a voice of a take, which is then no longer a take.
func (s *Shelf) Create(n core.NewVoice) (core.ClonedVoice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !n.Agreed {
		return core.ClonedVoice{}, core.Userf(nil, "Confirm first that this is your voice, or that you may use it.")
	}
	if !validLanguage.MatchString(n.Language) {
		return core.ClonedVoice{}, core.Userf(nil, "Choose the language that is spoken in the recording.")
	}
	name, err := s.freeName(n.Name, "")
	if err != nil {
		return core.ClonedVoice{}, err
	}
	take, err := s.findTake(n.Take)
	if err != nil {
		return core.ClonedVoice{}, err
	}
	if !take.Usable {
		return core.ClonedVoice{}, core.Userf(nil, "%s", take.Findings[0].Message)
	}
	now := time.Now().UnixMilli()
	v := core.ClonedVoice{ID: newID(), Name: name, Language: n.Language, Created: now, Agreed: now, Level: n.Level}
	if err := s.build(&v, s.take(n.Take)); err != nil {
		return core.ClonedVoice{}, errors.Join(store.SaveError(err, "the voice", s.voices), os.RemoveAll(s.voice(v.ID)))
	}
	if err := remove(s.take(n.Take)); err != nil { // the voice is what counts
		slog.Warn("take not removed", "error", err)
	}
	return v, nil
}

// build fills the folder of a new voice.
func (s *Shelf) build(v *core.ClonedVoice, take string) error {
	from, err := original(take)
	if err != nil {
		return err
	}
	dir := s.voice(v.ID)
	if err := copyFile(from, filepath.Join(dir, filepath.Base(from))); err != nil {
		return err
	}
	if v.Seconds, err = makeModelFile(dir, from, v.Level); err != nil {
		return err
	}
	return s.write(*v)
}

// makeModelFile saves the part of a recording that the models hear in dir, and
// returns its length.
func makeModelFile(dir, recording string, level bool) (float64, error) {
	c, err := sound.Load(recording, MaxLength)
	if err != nil {
		return 0, err
	}
	h := listen(c)
	if h.empty {
		return 0, core.Userf(nil, "No voice could be made out in this recording. Choose another one.")
	}
	c = forModels(c, h, level)
	return c.Seconds(), saveWAV(filepath.Join(dir, modelFile), c)
}

// write leaves out what depends on the state of the folder.
func (s *Shelf) write(v core.ClonedVoice) error {
	path := filepath.Join(s.voice(v.ID), voiceFile)
	v.URL, v.Missing = "", false
	return store.WriteJSON(path, v)
}

// freeName cleans a typed name and refuses one that another voice has.
func (s *Shelf) freeName(typed, id string) (string, error) {
	name := composed(strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(typed, ""))), " "))
	if name == "" {
		return "", core.Userf(nil, "Type a name for the voice.")
	}
	if utf8.RuneCountInString(name) > maxName {
		return "", core.Userf(nil, "This name is too long. Use %d characters at most.", maxName)
	}
	all, err := s.list()
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(all, func(v core.ClonedVoice) bool { return v.ID != id && strings.EqualFold(composed(v.Name), name) }) {
		return "", core.Userf(nil, "You already have a voice called %s. Choose another name.", name)
	}
	return name, nil
}

// composed writes every letter with its accents as one character. Names of files
// from a Mac have them apart, which looks the same.
func composed(name string) string { return norm.NFC.String(name) }

// Rename gives a voice another name. Clips made with it keep the old one.
func (s *Shelf) Rename(id, name string) (core.ClonedVoice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := s.find(id)
	if err != nil {
		return v, err
	}
	old := v.Name
	if v.Name, err = s.freeName(name, id); err == nil {
		err = store.SaveError(s.write(v), "the new name", s.voices)
	}
	if err != nil {
		v.Name = old
	}
	return v, err
}

// Delete removes one voice for good. Clips made with it stay.
func (s *Shelf) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.find(id); errors.Is(err, ErrNoVoice) {
		return err
	}
	if err := remove(s.voice(id)); err != nil { // also a damaged one
		return core.Userf(err, "The voice could not be deleted, because it is being used. Wait until the clip is finished and try again.")
	}
	return nil
}

// remove deletes a folder. It is renamed first, which fails as a whole while
// Windows has a file of it open, so that nothing is left half deleted.
func remove(dir string) error {
	aside := filepath.Join(filepath.Dir(dir), trash+filepath.Base(dir))
	if err := store.Rename(dir, aside); err != nil {
		return err
	}
	if err := os.RemoveAll(aside); err != nil {
		slog.Warn("deleted voice still on the disk until the next start", "error", err)
	}
	return nil
}

// File returns what the models hear of a voice.
func (s *Shelf) File(id string) (string, error) {
	c, _, err := s.Clone(id)
	return c.WAV, err
}

// Clone finds the recording behind core.SynthRequest.Clone, and the name to
// show for it. Besides the id of a voice, ref can be TakeRef of a take.
func (s *Shelf) Clone(ref string) (c core.Clone, name string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, level, ok := parseTakeRef(ref); ok {
		return s.cloneOfTake(id, level)
	}
	v, err := s.find(ref)
	if err != nil {
		return core.Clone{}, "", err
	}
	if v.Missing {
		return core.Clone{}, "", core.Userf(nil, "The recording of the voice %s is gone, so it cannot be used any more. Choose another voice, or record it again.", v.Name)
	}
	dir := s.voice(ref)
	c, err = prepared(ref, dir, dir, v.Level)
	return c, v.Name, err
}

// prepared returns the recording in dir for the engines. The part that the
// models hear is made from the original when it is not there.
func prepared(id, dir, originalDir string, level bool) (core.Clone, error) {
	c := core.Clone{ID: id, WAV: filepath.Join(dir, modelFile), CacheDir: filepath.Join(dir, cacheFolder)}
	if err := os.MkdirAll(c.CacheDir, 0o755); err != nil {
		return core.Clone{}, store.SaveError(err, "the voice", dir)
	}
	if exists(c.WAV) {
		return c, nil
	}
	from, err := original(originalDir)
	if err == nil {
		_, err = makeModelFile(dir, from, level)
	}
	if err != nil {
		return core.Clone{}, store.SaveError(err, "the voice", dir)
	}
	return c, nil
}
