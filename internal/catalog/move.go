package catalog

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

// move brings all downloads to a new folder. On the same drive files are
// renamed; otherwise they are copied, and the originals stay until the end.
type move struct {
	c        *Catalog
	from, to string
	files    []diskFile
	renamed  []diskFile
	copied   []diskFile
	total    int64
	done     int64
	progress func(done, total int64)
}

// MoveTo moves all downloaded models to another folder and uses it from then
// on. commit is called when every file is in place, and should save the new
// setting. If anything fails before that, or ctx is cancelled, everything is put
// back. leftBehind lists old copies that could not be deleted afterwards. Stop
// downloads and unload the model first.
func (c *Catalog) MoveTo(ctx context.Context, dir string, progress func(done, total int64), commit func() error) (leftBehind []string, err error) {
	c.change.Lock()
	defer c.change.Unlock()
	m := &move{c: c, from: c.ModelsDir(), to: filepath.Clean(dir), progress: progress}
	if err := m.checkFolders(); err != nil {
		return nil, err
	}
	for _, spec := range c.Models() {
		m.files = append(m.files, c.downloaded(spec)...)
	}
	for _, f := range m.files {
		m.total += f.bytes
	}
	err = m.run(ctx)
	if err == nil {
		err = commit()
	}
	if err != nil {
		return nil, errors.Join(err, m.undo())
	}
	m.switchOver()
	leftBehind = m.cleanUp()
	c.saveRecords()
	return leftBehind, nil
}

func (m *move) checkFolders() error {
	if !filepath.IsAbs(m.to) {
		return core.Userf(nil, "Choose a complete folder path for the models.")
	}
	if m.to == m.from || store.SameFile(m.to, m.from) {
		return core.Userf(nil, "The models are already in this folder.")
	}
	if inside(m.from, m.to) || inside(m.to, m.from) {
		return core.Userf(nil, "The new folder and the old one cannot be inside each other. Choose another folder.")
	}
	if err := os.MkdirAll(m.to, 0o755); err != nil {
		return store.SaveError(err, "the models", m.to)
	}
	return nil
}

func (m *move) run(ctx context.Context) error {
	canRename := true
	for _, f := range m.files {
		if err := ctx.Err(); err != nil {
			return err
		}
		target := filepath.Join(m.to, f.rel)
		if exists(target) {
			if err := m.checkExisting(ctx, f, target); err != nil {
				return err
			}
			m.copied = append(m.copied, diskFile{path: f.path}) // nothing to undo, but the original can go
			m.advance(f.bytes)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return store.SaveError(err, "the models", m.to)
		}
		if canRename && os.Rename(f.path, target) == nil {
			m.renamed = append(m.renamed, f)
			m.advance(f.bytes)
			continue
		}
		if canRename { // another drive
			canRename = false
			if err := m.checkSpace(); err != nil {
				return err
			}
		}
		if err := store.CopyFile(ctx, f.path, target, func(n int) { m.advance(int64(n)) }); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return store.SaveError(err, "the models", m.to)
		}
		m.copied = append(m.copied, f)
	}
	return nil
}

func (m *move) advance(n int64) {
	m.done += n
	m.progress(m.done, m.total)
}

// checkExisting accepts a file that is already in the new folder only when it is
// the same one.
func (m *move) checkExisting(ctx context.Context, f diskFile, target string) error {
	if filepath.Ext(f.path) == store.PartSuffix {
		return nil // the unfinished download over there is as good as ours
	}
	m.c.mu.RLock()
	want := m.c.records[f.path].SHA256
	m.c.mu.RUnlock()
	if want == "" {
		var err error
		if want, err = hashFile(ctx, f.path); err != nil {
			return err
		}
	}
	got, err := hashFile(ctx, target)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || got != want {
		return core.Userf(err, "The new folder already has a different file at %s. Choose an empty folder.", f.rel)
	}
	return nil
}

func (m *move) checkSpace() error {
	free, err := m.c.opt.FreeDisk(m.to)
	if err != nil {
		return core.Userf(err, "The drive with %s cannot be read.", m.to)
	}
	if need := m.total - m.done; uint64(need) > free {
		return core.Userf(nil, "The models need %s, but only %s is free on that drive.", core.Size(need), core.Size(int64(free)))
	}
	return nil
}

func (m *move) undo() error {
	var failed []error
	for _, f := range m.renamed {
		failed = append(failed, store.Rename(filepath.Join(m.to, f.rel), f.path))
	}
	for _, f := range m.copied {
		if f.rel != "" {
			failed = append(failed, os.Remove(filepath.Join(m.to, f.rel)))
		}
	}
	m.removeEmpty(m.to)
	return errors.Join(failed...)
}

// switchOver uses the new folder and carries the check results over.
func (m *move) switchOver() {
	m.c.mu.Lock()
	defer m.c.mu.Unlock()
	for _, f := range m.files {
		r, ok := m.c.records[f.path]
		target := filepath.Join(m.to, f.rel)
		st, err := os.Stat(target)
		delete(m.c.records, f.path)
		if ok && err == nil && st.Size() == r.Bytes {
			r.Modified = st.ModTime().UnixNano()
			m.c.records[target] = r
		}
	}
	m.c.modelsDir = m.to
}

func (m *move) cleanUp() (leftBehind []string) {
	for _, f := range m.copied {
		if err := os.Remove(f.path); err != nil {
			leftBehind = append(leftBehind, f.path)
		}
	}
	m.removeEmpty(m.from)
	return leftBehind
}

func (m *move) removeEmpty(root string) {
	for _, spec := range m.c.Models() {
		removeEmptyFolders(filepath.Join(root, spec.ID))
	}
}
