package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

// record remembers the checksum a file had when it was read completely. It
// holds as long as size and date stay the same.
type record struct {
	Bytes    int64  `json:"bytes"`
	Modified int64  `json:"modified"` // unix ns
	SHA256   string `json:"sha256"`
}

type fileState int

const (
	absent    fileState = iota // not there, or certainly not the right file
	unchecked                  // right size, content unknown
	verified
)

// look judges a file without reading it.
func (c *Catalog) look(path string, f core.File) fileState {
	if path == "" {
		return absent
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() != f.Bytes {
		return absent
	}
	c.mu.RLock()
	r, ok := c.records[path]
	c.mu.RUnlock()
	switch {
	case !ok || r.Bytes != st.Size() || r.Modified != st.ModTime().UnixNano():
		return unchecked
	case r.SHA256 != f.SHA256:
		return absent
	}
	return verified
}

// check reads a file if that was not done before, and reports whether it is the
// right one.
func (c *Catalog) check(ctx context.Context, path string, f core.File) (bool, error) {
	switch c.look(path, f) {
	case verified:
		return true, nil
	case absent:
		return false, nil
	}
	before, err := os.Stat(path)
	if err != nil {
		return false, nil
	}
	sum, err := hashFile(ctx, path)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil {
		return false, core.Userf(err, "Can't read %s. Check its permissions.", path)
	}
	c.remember(path, record{before.Size(), before.ModTime().UnixNano(), sum})
	c.saveRecords()
	return sum == f.SHA256, nil
}

func hashFile(ctx context.Context, path string) (string, error) {
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := in.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			return hex.EncodeToString(h.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}

func (c *Catalog) remember(path string, r record) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.records[path] = r
}

// saveRecords only logs a failure: without the list, files are read once more
// after the next start.
func (c *Catalog) saveRecords() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := store.WriteJSON(c.opt.RecordFile, c.records); err != nil {
		slog.Warn("list of checked model files not saved", "error", err)
	}
}

// Saved records a file that the downloader has just verified.
func (c *Catalog) Saved(path, sha256 string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	c.remember(path, record{st.Size(), st.ModTime().UnixNano(), sha256})
	c.saveRecords()
	return nil
}

// Refresh checks every file that has not been checked yet, which can take a
// while after models were copied by hand. changed is called with the id of each
// model that gained files. Run it in the background after start.
func (c *Catalog) Refresh(ctx context.Context, changed func(model string)) error {
	var failed []error
	for _, spec := range c.Models() {
		n, err := c.verify(ctx, spec, c.inModels)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if n > 0 {
			changed(spec.ID)
		}
		failed = append(failed, err)
	}
	return errors.Join(failed...)
}

// verify checks the unchecked files of one model in one place and counts the
// good ones. A file that cannot be read does not keep it from the others.
func (c *Catalog) verify(ctx context.Context, spec *core.ModelSpec, place func(*core.ModelSpec, string) string) (good int, err error) {
	var failed []error
	for _, f := range spec.Files {
		path := place(spec, f.Path)
		if c.look(path, f) != unchecked {
			continue
		}
		ok, err := c.check(ctx, path, f)
		if ok {
			good++
		}
		failed = append(failed, err)
	}
	return good, errors.Join(failed...)
}

type diskFile struct {
	path  string // absolute
	rel   string // inside the models folder
	bytes int64
}

// downloaded lists what the app has put in a model's folder: files of the
// current description, unfinished ones, and files an older description had.
// Anything else there belongs to the user and is left alone.
func (c *Catalog) downloaded(spec *core.ModelSpec) []diskFile {
	root := c.ModelsDir()
	folder := filepath.Join(root, spec.ID)
	names := map[string]bool{}
	for _, f := range spec.Files {
		path := c.inModels(spec, f.Path)
		names[path], names[path+store.PartSuffix] = true, true
	}
	c.mu.RLock()
	for path := range c.records {
		if inside(folder, path) {
			names[path] = true
		}
	}
	c.mu.RUnlock()
	var out []diskFile
	for path := range names {
		st, err := os.Stat(path)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		if rel, err := filepath.Rel(root, path); err == nil {
			out = append(out, diskFile{path, rel, st.Size()})
		}
	}
	return out
}

func inside(folder, path string) bool {
	rel, err := filepath.Rel(folder, path)
	return err == nil && rel != "." && filepath.IsLocal(rel)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}
