// Package catalog knows the models: their descriptions, and which of their
// files are on this computer.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

// Options says where everything is.
type Options struct {
	Builtin      fs.FS                               // the embedded descriptions
	UserDir      string                              // the user's own descriptions
	ModelsDir    string                              // downloads; can be changed later
	BundledDir   string                              // read-only files shipped with the app, or ""
	RecordFile   string                              // remembers which files were verified
	EngineExists func(name string) bool              // nil = ask core
	FreeDisk     func(folder string) (uint64, error) // checked before moving models
}

// Catalog is safe for concurrent use.
type Catalog struct {
	opt    Options
	change sync.Mutex // held while files are removed or moved

	mu        sync.RWMutex
	specs     []*core.ModelSpec
	modelsDir string
	records   map[string]record // by absolute path
}

// Open reads all descriptions and checks the bundled files. refused describes
// the user's files that could not be used.
func Open(ctx context.Context, opt Options) (c *Catalog, refused []string, err error) {
	if opt.EngineExists == nil {
		opt.EngineExists = func(name string) bool { _, ok := core.EngineByName(name); return ok }
	}
	c = &Catalog{opt: opt, modelsDir: opt.ModelsDir, records: map[string]record{}}
	if err := store.ReadJSON(opt.RecordFile, &c.records); err != nil || c.records == nil { // nil: the file says "null"
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("model files will be checked again", "error", err)
		}
		c.records = map[string]record{}
	}
	if refused, err = c.Reload(); err != nil {
		return nil, nil, err
	}
	for _, spec := range c.Models() {
		if _, err := c.verify(ctx, spec, c.inBundle); err != nil {
			slog.Warn("bundled model not usable", "model", spec.ID, "error", err)
		}
	}
	return c, refused, ctx.Err()
}

// Reload reads all descriptions again. refused describes files that could not
// be used, one sentence each.
func (c *Catalog) Reload() (refused []string, err error) {
	specs, refused, err := loadAll(c.opt.Builtin, c.opt.UserDir, c.opt.EngineExists)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.specs = specs
	return refused, nil
}

// Models returns all models in display order. They must not be changed.
func (c *Catalog) Models() []*core.ModelSpec {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return slices.Clone(c.specs)
}

// Model returns one model, which must not be changed.
func (c *Catalog) Model(id string) (*core.ModelSpec, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, s := range c.specs {
		if s.ID == id {
			return s, nil
		}
	}
	return nil, core.Userf(fmt.Errorf("catalog: no model %q", id), "This model isn't available. Choose another model.")
}

// ModelsDir returns the folder that holds the downloads.
func (c *Catalog) ModelsDir() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.modelsDir
}

// SetModelsDir uses another folder and leaves the old one as it is. commit
// should save the new setting. Call Refresh afterwards to check what is in the
// folder.
func (c *Catalog) SetModelsDir(dir string, commit func() error) error {
	c.change.Lock()
	defer c.change.Unlock()
	if err := makeWritable(dir); err != nil {
		return err
	}
	if err := commit(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.modelsDir = dir
	return nil
}

// makeWritable creates a folder for models when needed, and refuses one that
// cannot be written to.
func makeWritable(dir string) error {
	err := os.MkdirAll(dir, 0o755)
	if err == nil {
		err = store.TryWriting(dir)
	}
	return store.SaveError(err, dir)
}

func (c *Catalog) inModels(spec *core.ModelSpec, path string) string {
	return filepath.Join(c.ModelsDir(), spec.ID, filepath.FromSlash(path))
}

// inBundle returns "" when the app was shipped without files.
func (c *Catalog) inBundle(spec *core.ModelSpec, path string) string {
	if c.opt.BundledDir == "" {
		return ""
	}
	return filepath.Join(c.opt.BundledDir, spec.ID, filepath.FromSlash(path))
}

// State is what the files on this computer say about a model.
type State struct {
	Installed []string         // File.Path of every verified file
	Partial   map[string]int64 // bytes that an interrupted download already has, by File.Path
	DiskBytes int64            // space used in the models folder, unfinished downloads included
	Bundled   bool             // at least one file came with the app
	Problem   string           // why the model cannot be used at all, or ""
}

// State is quick: it looks at sizes and dates only. A file that has not been
// checked yet is not listed; Refresh takes care of those.
func (c *Catalog) State(id string) (State, error) {
	spec, err := c.Model(id)
	if err != nil {
		return State{}, err
	}
	st := State{Installed: []string{}, Partial: map[string]int64{}}
	if !c.opt.EngineExists(spec.Engine) {
		st.Problem = "This app version can't run this model"
	}
	for _, f := range spec.Files {
		if c.look(c.inBundle(spec, f.Path), f) == verified {
			st.Bundled = true
			st.Installed = append(st.Installed, f.Path)
		} else if c.look(c.inModels(spec, f.Path), f) == verified {
			st.Installed = append(st.Installed, f.Path)
		} else if have := f.Bytes - c.Remaining(spec, f); have > 0 {
			st.Partial[f.Path] = have
		}
	}
	for _, f := range c.downloaded(spec) {
		st.DiskBytes += f.bytes
	}
	return st, nil
}

// checkChoice refuses choices that name something the model does not have:
// they would seem to need no files.
func checkChoice(spec *core.ModelSpec, ch core.Choice) error {
	variant := spec.Variant(ch.Variant)
	switch {
	case variant == nil:
		return fmt.Errorf("catalog: %s has no variant %q", spec.ID, ch.Variant)
	case ch.Language != "" && spec.Language(ch.Language) == nil:
		return core.Userf(nil, "%s doesn't speak this language. Choose another language or model.", spec.Name)
	case ch.Language != "" && !variant.Speaks(ch.Language):
		return core.Userf(nil, "%s (%s) doesn't speak %s. Choose another model size.", spec.Name, variant.Label, spec.Language(ch.Language).Name)
	case ch.Cloning && !spec.Capabilities.Cloning:
		return core.Userf(nil, "%s can't clone voices. Choose a ready-made voice.", spec.Name)
	case ch.Voice != "" && spec.Voice(ch.Voice) == nil:
		return core.Userf(nil, "This voice isn't available. Choose another voice.")
	}
	return nil
}

// Missing lists the files a choice still needs. Files that were never checked,
// for example copied from another computer, are checked now.
func (c *Catalog) Missing(ctx context.Context, id string, ch core.Choice) ([]core.File, error) {
	spec, err := c.Model(id)
	if err != nil {
		return nil, err
	}
	if err := checkChoice(spec, ch); err != nil {
		return nil, err
	}
	var out []core.File
	for _, f := range spec.Needed(ch) {
		path, err := c.find(ctx, spec, f)
		if err != nil {
			return nil, err
		}
		if path == "" {
			out = append(out, f)
		}
	}
	return out, nil
}

// Files returns the function that engines use to find their files: it turns a
// File.Path into the absolute path of the verified file.
func (c *Catalog) Files(ctx context.Context, id string) (func(path string) (string, error), error) {
	spec, err := c.Model(id)
	if err != nil {
		return nil, err
	}
	return func(path string) (string, error) {
		for _, f := range spec.Files {
			if f.Path != path {
				continue
			}
			found, err := c.find(ctx, spec, f)
			if err == nil && found == "" {
				err = core.Userf(nil, "A file of %s is missing or damaged. Download it again.", spec.Name)
			}
			return found, err
		}
		return "", fmt.Errorf("catalog: %s does not list a file %q", spec.ID, path)
	}, nil
}

// find returns the path of a verified copy, or "".
func (c *Catalog) find(ctx context.Context, spec *core.ModelSpec, f core.File) (string, error) {
	for _, path := range []string{c.inBundle(spec, f.Path), c.inModels(spec, f.Path)} {
		ok, err := c.check(ctx, path, f)
		if ok || err != nil {
			return path, err
		}
	}
	return "", nil
}
