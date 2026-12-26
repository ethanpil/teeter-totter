package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

// Unfinished describes a clip while it is being made, so that its finished
// parts can be saved if the app stops without warning.
type Unfinished struct {
	Clip  core.Clip `json:"clip"`
	Title string    `json:"title"` // the name it should get
	Sound string    `json:"sound"` // the file under construction, in the clip's hidden folder
	// Owner names the copy of the app that is at work. Two copies, also on two
	// computers, can share a history folder.
	Owner string `json:"owner"`
}

// abandonedAfter is how long the notes of another copy must be unchanged.
const abandonedAfter = 24 * time.Hour

// Note remembers how far a clip is. Add and Discard remove the note.
func (l *Library) Note(u Unfinished) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return store.WriteJSON(filepath.Join(l.side(u.Clip.ID), workFile), u)
}

// Unfinished returns the clips that were being made when the app stopped. Call
// it before owner starts any work.
func (l *Library) Unfinished(owner string) ([]Unfinished, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	sides, err := os.ReadDir(filepath.Join(l.dir, sideFolder))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Unfinished
	for _, d := range sides {
		id := d.Name()
		if !d.IsDir() || !validID.MatchString(id) {
			continue
		}
		u, changed, err := l.readNote(id)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			slog.Warn("unfinished clip skipped", "id", id, "error", err)
		case u.Owner != owner && time.Since(changed) <= abandonedAfter:
		case exists(filepath.Join(l.side(id), clipFile)):
			if err := l.finishAdd(u); err != nil {
				slog.Warn("sound file not moved to its place", "id", id, "error", err)
			}
		default:
			out = append(out, u)
		}
	}
	return out, nil
}

// finishAdd does what Add could not: the app stopped before the sound file was in
// its place, or another program held the original after it was copied. A file that
// somebody changed since is left alone, and so is the original then. One that
// somebody removed does not come back.
func (l *Library) finishAdd(u Unfinished) error {
	c, err := l.readClip(u.Clip.ID)
	if err != nil {
		return err
	}
	audio, path := filepath.Join(l.side(c.ID), u.Sound), filepath.Join(l.dir, c.Name)
	if exists(audio) {
		st, err := os.Stat(path)
		switch {
		case err == nil && st.Size() == 0: // the name was only claimed
			err = moveFile(audio, path)
		case errors.Is(err, fs.ErrNotExist), err == nil && st.Size() == c.Bytes:
			err = remove(audio)
		}
		if err != nil || exists(audio) {
			return err
		}
	}
	return removeIfThere(filepath.Join(l.side(c.ID), workFile))
}

func (l *Library) readNote(id string) (u Unfinished, changed time.Time, err error) {
	path := filepath.Join(l.side(id), workFile)
	st, err := os.Stat(path)
	if err != nil {
		return u, changed, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return u, changed, err
	}
	err = json.Unmarshal(b, &u)
	// The folder may come from someone else, so the name must not lead outside.
	u.Clip.ID, u.Sound = id, filepath.Base(u.Sound)
	if err == nil && strings.Trim(u.Sound, `./\`) == "" {
		err = fmt.Errorf("bad file name %q", u.Sound)
	}
	return u, st.ModTime(), err
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
