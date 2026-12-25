package voices

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/store"
)

const (
	takeFile = "take.json"
	takeRef  = "take:"
	levelRef = ":level"
	maxPeaks = 400
	// maxFile allows for five minutes in the best quality of a sound studio.
	maxFile = 200_000_000
)

// IsTake reports whether a reference means a take and not a voice.
func IsTake(ref string) bool { return strings.HasPrefix(ref, takeRef) }

// parseTakeRef reads "take:<id>", which is the recording as it is, and
// "take:<id>:level", which is the recording with its loudness evened out.
func parseTakeRef(ref string) (id string, level, ok bool) {
	id, ok = strings.CutPrefix(ref, takeRef)
	id, level = strings.CutSuffix(id, levelRef)
	return id, level, ok
}

func (s *Shelf) take(id string) string { return filepath.Join(s.takes, id) }

// originals are the names that the untouched recording can have.
var originals = []string{"recording.wav", "recording.mp3"}

// original returns the untouched recording in the folder of a voice or take.
func original(dir string) (string, error) {
	for _, name := range originals {
		if path := filepath.Join(dir, name); exists(path) {
			return path, nil
		}
	}
	return "", fmt.Errorf("recording in %s: %w", dir, fs.ErrNotExist)
}

// Add copies a file that someone chose and checks it.
func (s *Shelf) Add(path string) (core.Take, error) {
	name := filepath.Base(path)
	st, err := os.Stat(path)
	switch {
	case err != nil:
		return core.Take{}, core.Userf(err, "%s could not be opened.", name)
	case !st.Mode().IsRegular():
		return core.Take{}, core.Userf(nil, "%s is not a file.", name)
	case st.Size() > maxFile:
		return core.Take{}, core.Userf(nil, "%s is larger than %s. Choose a shorter recording.", name, core.Size(maxFile))
	}
	c, err := sound.Load(path, MaxLength)
	if err != nil {
		return core.Take{}, err
	}
	ext, err := kind(path)
	if err != nil {
		return core.Take{}, core.Userf(err, "%s could not be opened.", name)
	}
	return s.keep(examine(c, name), func(dir string) error { return copyFile(path, filepath.Join(dir, "recording"+ext)) })
}

// kind returns the extension that fits the content: names can be wrong.
func kind(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 4)
	if _, err := f.Read(head); err != nil {
		return "", err
	}
	if string(head) == "RIFF" {
		return ".wav", nil
	}
	return ".mp3", nil
}

// AddRecorded keeps a recording from the microphone and checks it. language is
// the one of the text that was read aloud.
func (s *Shelf) AddRecorded(c sound.Clip, language string) (core.Take, error) {
	t := examine(c, "")
	t.Language = language
	return s.keep(t, func(dir string) error { return saveWAV(filepath.Join(dir, "recording.wav"), c) })
}

func (s *Shelf) keep(t core.Take, save func(dir string) error) (core.Take, error) {
	t.ID, t.Created = newID(), time.Now().UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.take(t.ID)
	err := os.MkdirAll(dir, 0o755)
	if err == nil {
		err = save(dir)
	}
	if err == nil {
		err = store.WriteJSON(filepath.Join(dir, takeFile), t)
	}
	if err != nil {
		return core.Take{}, errors.Join(store.SaveError(err, "the recording", s.takes), os.RemoveAll(dir))
	}
	return t, nil
}

func examine(c sound.Clip, source string) core.Take {
	found := listen(c).findings(source != "")
	if found == nil {
		found = []core.TakeCheck{}
	}
	return core.Take{Source: source, Seconds: c.Seconds(), Findings: found, Usable: usable(found), Peaks: peaks(c, maxPeaks)}
}

func copyFile(from, to string) error { return store.CopyFile(context.Background(), from, to, nil) }

// Takes returns the recordings that are not a voice yet, oldest first. Damaged
// ones are left out and reported in the log.
func (s *Shelf) Takes() ([]core.Take, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids, err := folders(s.takes)
	out := []core.Take{}
	for _, id := range ids {
		t, err := s.readTake(id)
		if err != nil {
			s.skip(id, err)
			continue
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b core.Take) int {
		return cmp.Or(cmp.Compare(a.Created, b.Created), strings.Compare(a.ID, b.ID))
	})
	return out, err
}

// readTake checks a recording again when only its description is missing or
// damaged, which happens when the app ends while it is written.
func (s *Shelf) readTake(id string) (core.Take, error) {
	path, err := original(s.take(id))
	if err != nil {
		return core.Take{}, err
	}
	var t core.Take
	if readJSON(filepath.Join(s.take(id), takeFile), &t) != nil || t.Peaks == nil || t.Findings == nil || !t.Usable && len(t.Findings) == 0 {
		c, err := sound.Load(path, MaxLength)
		if err != nil {
			return core.Take{}, err
		}
		st, err := os.Stat(path)
		if err != nil {
			return core.Take{}, err
		}
		t = examine(c, "")
		t.Created = st.ModTime().UnixMilli()
		if err := store.WriteJSON(filepath.Join(s.take(id), takeFile), t); err != nil {
			slog.Warn("take will be checked again next time", "error", err)
		}
	}
	t.ID = id
	return t, nil
}

func (s *Shelf) findTake(id string) (core.Take, error) {
	gone := func(cause error) error {
		return core.Userf(cause, "This recording is no longer there. Record or open another one.")
	}
	if !validID.MatchString(id) || !exists(s.take(id)) {
		return core.Take{}, gone(fmt.Errorf("%w: take %q", ErrNoVoice, id))
	}
	t, err := s.readTake(id)
	if err != nil {
		return t, gone(err)
	}
	return t, nil
}

// Discard removes one take for good.
func (s *Shelf) Discard(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.findTake(id); errors.Is(err, ErrNoVoice) {
		return err
	}
	if err := remove(s.take(id)); err != nil {
		return core.Userf(err, "The recording could not be deleted, because it is being used. Wait until the preview is finished and try again.")
	}
	return nil
}

// TakeFile returns the recording of a take as it was made.
func (s *Shelf) TakeFile(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.findTake(id); err != nil {
		return "", err
	}
	return original(s.take(id))
}

func (s *Shelf) cloneOfTake(id string, level bool) (core.Clone, string, error) {
	if _, err := s.findTake(id); err != nil {
		return core.Clone{}, "", err
	}
	folder := "plain"
	if level {
		folder = "level"
	}
	c, err := prepared(id+"-"+folder, filepath.Join(s.take(id), folder), s.take(id), level)
	return c, "Recording", err
}
