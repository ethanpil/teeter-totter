// Package library keeps the history folder: one sound file per clip, and a
// hidden folder beside them with what is needed to show, repeat or repair each
// clip. The folder is the only record, so it can be moved, copied or shared. No
// file is ever removed unless the user asks for it.
package library

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

const (
	sideFolder = ".teeter-totter"
	clipFile   = "clip.json"
	workFile   = "unfinished.json"
	spareFile  = "spare"
)

// ErrNoClip is the cause of the error for a clip that is not in the folder.
var ErrNoClip = errors.New("library: no such clip")

// Library is one history folder. It is safe for concurrent use.
type Library struct {
	mu    sync.Mutex
	dir   string
	clips map[string]*entry // nil value: the description is damaged, do not try again
}

type entry struct {
	clip      core.Clip // without Trace
	sideBytes int64
}

// Usage is the space the history takes.
type Usage struct {
	Clips int
	Bytes int64 // sound files and kept sections
}

// Open uses a folder, which need not exist yet.
func Open(dir string) *Library {
	return &Library{dir: dir, clips: map[string]*entry{}}
}

// SetDir switches to another folder. Clips in the old one stay there.
func (l *Library) SetDir(dir string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if dir != l.dir {
		l.dir, l.clips = dir, map[string]*entry{}
	}
}

func (l *Library) Dir() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.dir
}

// NewID returns an id for a clip. Ids sort by time.
func NewID() string {
	var b [4]byte
	rand.Read(b[:])
	return time.Now().UTC().Format("20060102-150405-") + hex.EncodeToString(b[:])
}

var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

func (l *Library) side(id string) string { return filepath.Join(l.dir, sideFolder, id) }

// Ready creates the folder when needed and checks that it can be written to.
// Call it before a long job.
func (l *Library) Ready() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.prepare(); err != nil {
		return store.SaveError(err, "clips", l.dir)
	}
	return store.SaveError(tryWriting(filepath.Join(l.dir, sideFolder)), "clips", l.dir)
}

func tryWriting(dir string) error {
	probe, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	return errors.Join(probe.Close(), os.Remove(probe.Name()))
}

// refused explains why a file in the folder could not be changed: the folder is
// read-only, or another program holds the file. what is "rename", for example.
func (l *Library) refused(err error, what, name string) error {
	if tryWriting(l.dir) != nil {
		return core.Userf(err, "Could not %s %s, because the history folder %s cannot be written to. Check its permissions.", what, name, l.dir)
	}
	return core.Userf(err, "Could not %s %s. Close other programs that use it and try again.", what, name)
}

func (l *Library) prepare() error {
	side := filepath.Join(l.dir, sideFolder)
	if st, err := os.Stat(side); err == nil && st.IsDir() {
		return nil
	}
	if err := os.MkdirAll(side, 0o755); err != nil {
		return err
	}
	if err := hide(side); err != nil { // some network drives cannot
		slog.Info("details folder stays visible", "error", err)
	}
	return nil
}

// WorkDir creates and returns the clip's hidden folder. Section files and the
// sound file under construction belong there.
func (l *Library) WorkDir(id string) (string, error) {
	if !validID.MatchString(id) {
		return "", fmt.Errorf("library: bad clip id %q", id)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	err := l.prepare()
	if err == nil {
		err = os.MkdirAll(l.side(id), 0o755)
	}
	return l.side(id), store.SaveError(err, "the clip", l.dir)
}

// Reserve takes disk space for the description of a clip with this text, so that
// a clip can still be added when the disk fills up while it is made. Add and
// Discard give the space back.
func (l *Library) Reserve(id, text string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	// The description repeats the text up to five times, for the Debug tab.
	return os.WriteFile(filepath.Join(l.side(id), spareFile), make([]byte, 1<<20+8*len(text)), 0o644)
}

// SectionFile is where the sound of one section is kept, counted from 0. The
// file exists only when the user keeps sections.
func (l *Library) SectionFile(id string, section int) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return filepath.Join(l.side(id), fmt.Sprintf("section-%04d.wav", section+1))
}

// Discard removes the working files of a clip that was never added.
func (l *Library) Discard(id string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("library: bad clip id %q", id)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := os.Stat(filepath.Join(l.side(id), clipFile)); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("library: clip %s is finished and is only removed by Delete", id)
	}
	return os.RemoveAll(l.side(id))
}

// Add moves a finished sound file into the history under a free name close to
// name, keeping the file's extension, and records the clip. audio is normally
// inside WorkDir(clip.ID). When it fails, audio stays where it was.
func (l *Library) Add(clip core.Clip, audio, name string) (core.Clip, error) {
	if !validID.MatchString(clip.ID) {
		return clip, fmt.Errorf("library: bad clip id %q", clip.ID)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.refresh(); err != nil {
		return clip, err
	}
	if l.clips[clip.ID] != nil {
		return clip, fmt.Errorf("library: clip %s exists already", clip.ID)
	}
	added, err := l.add(clip, audio, name)
	return added, store.SaveError(err, "the clip", l.dir)
}

func (l *Library) add(clip core.Clip, audio, name string) (core.Clip, error) {
	st, err := os.Stat(audio)
	if err != nil {
		return clip, fmt.Errorf("library: finished sound file: %w", err)
	}
	if err := l.prepare(); err != nil {
		return clip, err
	}
	if err := removeIfThere(filepath.Join(l.side(clip.ID), spareFile)); err != nil {
		slog.Warn("reserved space not given back", "error", err)
	}
	ext := strings.ToLower(filepath.Ext(audio))
	clip.Name, err = l.claim(name, ext)
	if err != nil {
		return clip, err
	}
	clip.Bytes = st.Size()
	if clip.Created == 0 {
		clip.Created = time.Now().UnixMilli()
	}
	path := filepath.Join(l.dir, clip.Name)
	if err = l.writeClip(clip); err == nil {
		err = moveFile(audio, path)
	}
	if err != nil {
		return clip, errors.Join(err, os.Remove(path), removeIfThere(filepath.Join(l.side(clip.ID), clipFile)))
	}
	if err := removeIfThere(filepath.Join(l.side(clip.ID), workFile)); err != nil {
		slog.Warn("working notes not removed", "error", err)
	}
	return l.keep(clip), nil
}

// claim reserves a free file name by creating an empty file. Names of clips
// whose file is missing count as taken: otherwise the lost clip would seem to
// be back with the wrong sound.
func (l *Library) claim(name, ext string) (string, error) {
	base := baseName(name, ext)
	if base == "" {
		base = "Clip"
	}
	for n := 1; ; n++ {
		full := base + ext
		if n > 1 {
			full = fmt.Sprintf("%s (%d)%s", base, n, ext)
		}
		if l.owner(full) != nil {
			continue
		}
		f, err := os.OpenFile(filepath.Join(l.dir, full), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return full, f.Close()
	}
}

// baseName cleans a typed name and drops an extension the user added.
func baseName(name, ext string) string {
	name = strings.TrimSpace(name)
	if e := filepath.Ext(name); ext != "" && strings.EqualFold(e, ext) {
		name = strings.TrimSuffix(name, e)
	}
	return store.CleanName(name)
}

func (l *Library) owner(name string) *entry {
	for _, e := range l.clips {
		if e != nil && strings.EqualFold(e.clip.Name, name) {
			return e
		}
	}
	return nil
}

// Update records a changed clip, for example after one section was made again.
// audio, when not empty, replaces the sound file. Name and Created stay.
func (l *Library) Update(clip core.Clip, audio string) (core.Clip, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := l.find(clip.ID); err != nil {
		return clip, err
	}
	old, err := l.readClip(clip.ID)
	if err != nil {
		return clip, err
	}
	clip.Name, clip.Created, clip.Bytes = old.Name, old.Created, old.Bytes
	if audio != "" {
		st, err := os.Stat(audio)
		if err != nil {
			return clip, fmt.Errorf("library: finished sound file: %w", err)
		}
		clip.Bytes = st.Size()
	}
	if err := l.writeClip(clip); err != nil {
		return clip, store.SaveError(err, "the clip's details", l.dir)
	}
	if audio != "" {
		if err := moveFile(audio, filepath.Join(l.dir, clip.Name)); err != nil {
			return clip, store.SaveError(errors.Join(err, l.writeClip(old)), "the clip", l.dir)
		}
	}
	return l.keep(clip), nil
}

// Rename gives a clip's sound file another name; the extension stays.
func (l *Library) Rename(id, name string) (core.Clip, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, err := l.find(id)
	if err != nil {
		return core.Clip{}, err
	}
	old := e.clip.Name
	ext := filepath.Ext(old)
	base := baseName(name, ext)
	if base == "" {
		return e.clip, core.Userf(nil, "Type a name for the file.")
	}
	next := base + ext
	if next == old {
		return e.clip, nil
	}
	if e.clip.Missing {
		return e.clip, core.Userf(nil, "%s is no longer in the history folder, so it cannot be renamed.", old)
	}
	from, to := filepath.Join(l.dir, old), filepath.Join(l.dir, next)
	if other := l.owner(next); (other != nil && other != e) || takenByOther(from, to) {
		return e.clip, core.Userf(nil, "There is already a file called %s. Choose another name.", next)
	}
	clip, err := l.readClip(id)
	if err != nil {
		return e.clip, err
	}
	if err := store.Rename(from, to); err != nil {
		return e.clip, l.refused(err, "rename", old)
	}
	clip.Name = next
	if err := l.writeClip(clip); err != nil {
		return e.clip, store.SaveError(errors.Join(err, store.Rename(to, from)), "the new name", l.dir)
	}
	return l.keep(clip), nil
}

// takenByOther is false when only the capitals of a name change on a file
// system that ignores them.
func takenByOther(from, to string) bool {
	b, err := os.Stat(to)
	if err != nil {
		return false
	}
	a, err := os.Stat(from)
	return err != nil || !os.SameFile(a, b)
}

// Delete removes clips for good, with their kept sections. It carries on after
// a failure and reports all of them.
func (l *Library) Delete(ids []string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var failed []error
	var names []string
	for _, id := range ids {
		e, err := l.find(id)
		if err != nil {
			return err
		}
		if err := l.delete(e.clip); err != nil {
			failed = append(failed, err)
			names = append(names, e.clip.Name)
			continue
		}
		delete(l.clips, id)
	}
	if len(failed) == 0 {
		return nil
	}
	return l.refused(errors.Join(failed...), "delete", strings.Join(names, ", "))
}

func (l *Library) delete(c core.Clip) error {
	if err := removeIfThere(filepath.Join(l.dir, c.Name)); err != nil {
		return err
	}
	return os.RemoveAll(l.side(c.ID))
}

// Copy writes a clip's sound file to another place.
func (l *Library) Copy(ctx context.Context, id, to string) error {
	c, err := l.Get(id)
	if err != nil {
		return err
	}
	if c.Missing {
		return core.Userf(nil, "%s is no longer in the history folder.", c.Name)
	}
	return store.SaveError(store.CopyFile(ctx, c.Path, to, nil), "the copy", filepath.Dir(to))
}

// Get returns one clip with its trace.
func (l *Library) Get(id string) (core.Clip, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, err := l.find(id)
	if err != nil {
		return core.Clip{}, err
	}
	full, err := l.readClip(id)
	if err != nil {
		return core.Clip{}, err
	}
	c := e.clip
	c.Trace = full.Trace
	return c, nil
}

// List returns all clips, newest first, without their traces. Clips whose sound
// file is gone are marked Missing.
func (l *Library) List() ([]core.Clip, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.refresh(); err != nil {
		return nil, err
	}
	out := make([]core.Clip, 0, len(l.clips))
	for _, e := range l.clips {
		if e != nil {
			out = append(out, e.clip)
		}
	}
	slices.SortFunc(out, func(a, b core.Clip) int {
		if a.Created != b.Created {
			return int(min(max(b.Created-a.Created, -1), 1))
		}
		return strings.Compare(b.ID, a.ID)
	})
	return out, nil
}

// Usage adds up the space used by the clips that are present.
func (l *Library) Usage() (Usage, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.refresh(); err != nil {
		return Usage{}, err
	}
	var u Usage
	for _, e := range l.clips {
		if e == nil {
			continue
		}
		u.Clips++
		u.Bytes += e.sideBytes
		if !e.clip.Missing {
			u.Bytes += e.clip.Bytes
		}
	}
	return u, nil
}

func (l *Library) find(id string) (*entry, error) {
	if err := l.refresh(); err != nil {
		return nil, err
	}
	if e := l.clips[id]; e != nil {
		return e, nil
	}
	return nil, core.Userf(fmt.Errorf("%w: %q", ErrNoClip, id), "This clip is no longer in the history folder.")
}

// refresh brings the list in line with the folder. Only descriptions not seen
// before are read, so it is quick even with thousands of clips.
func (l *Library) refresh() error {
	files, err := os.ReadDir(l.dir)
	if errors.Is(err, fs.ErrNotExist) && isDir(filepath.Dir(l.dir)) {
		clear(l.clips) // nothing has been saved yet
		return nil
	}
	if err != nil {
		clear(l.clips)
		return core.Userf(err, "The history folder %s cannot be opened. If it is on a removable drive, connect the drive, or choose another folder in Settings.", l.dir)
	}
	sides, err := os.ReadDir(filepath.Join(l.dir, sideFolder))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return core.Userf(err, "The details of your clips in %s cannot be opened.", filepath.Join(l.dir, sideFolder))
	}
	l.syncClips(sides)
	present := make(map[string]bool, len(files))
	for _, f := range files {
		present[f.Name()] = true
	}
	for _, e := range l.clips {
		if e == nil {
			continue
		}
		e.clip.Missing = !present[e.clip.Name]
		if e.clip.Missing { // the system may spell the name differently
			_, err := os.Stat(e.clip.Path)
			e.clip.Missing = err != nil
		}
	}
	return nil
}

func (l *Library) syncClips(sides []os.DirEntry) {
	there := make(map[string]bool, len(sides))
	for _, d := range sides {
		id := d.Name()
		if !d.IsDir() || !validID.MatchString(id) {
			continue
		}
		there[id] = true
		if _, known := l.clips[id]; known {
			continue
		}
		c, err := l.readClip(id)
		if errors.Is(err, fs.ErrNotExist) {
			continue // still being made; see Unfinished for those left by a crash
		}
		if err != nil {
			slog.Warn("clip skipped", "id", id, "error", err)
			l.clips[id] = nil
			continue
		}
		l.keep(c)
	}
	for id := range l.clips {
		if !there[id] {
			delete(l.clips, id)
		}
	}
}

// keep puts a clip in the list and returns it as others see it.
func (l *Library) keep(c core.Clip) core.Clip {
	c.Path = filepath.Join(l.dir, c.Name)
	c.Missing = false
	slim := c
	slim.Trace = nil
	l.clips[c.ID] = &entry{clip: slim, sideBytes: folderBytes(l.side(c.ID))}
	return c
}

func (l *Library) readClip(id string) (core.Clip, error) {
	var c core.Clip
	b, err := os.ReadFile(filepath.Join(l.side(id), clipFile))
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	// The folder may come from someone else, so the name must not lead outside.
	if c.Name == "" || c.Name == "." || !filepath.IsLocal(c.Name) || strings.ContainsAny(c.Name, `/\`) {
		return c, fmt.Errorf("bad file name %q", c.Name)
	}
	c.ID = id
	return c, nil
}

// writeClip leaves out what depends on where the folder is.
func (l *Library) writeClip(c core.Clip) error {
	c.Path, c.URL, c.Missing = "", "", false
	return store.WriteJSON(filepath.Join(l.side(c.ID), clipFile), c)
}

func moveFile(from, to string) error {
	if store.Rename(from, to) == nil {
		return nil
	}
	// Another drive, or a file system that cannot rename: copy instead.
	if err := store.CopyFile(context.Background(), from, to, nil); err != nil {
		return err
	}
	return os.Remove(from)
}

func removeIfThere(path string) error {
	if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func folderBytes(dir string) int64 {
	files, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var n int64
	for _, f := range files {
		if info, err := f.Info(); err == nil && info.Mode().IsRegular() {
			n += info.Size()
		}
	}
	return n
}
