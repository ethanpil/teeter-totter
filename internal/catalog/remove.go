package catalog

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

// Remove deletes downloads. An empty choice removes everything of the model.
// Otherwise an empty field means "any", and files that another installed choice
// needs stay: to remove a voice completely, name only the voice. Stop downloads
// and unload the model first.
func (c *Catalog) Remove(id string, ch core.Choice) error {
	c.change.Lock()
	defer c.change.Unlock()
	spec, err := c.Model(id)
	if err != nil {
		return err
	}
	var paths []string
	if ch == (core.Choice{}) {
		for _, f := range c.downloaded(spec) {
			paths = append(paths, f.path)
		}
	} else {
		for _, p := range c.removable(spec, ch) {
			full := c.inModels(spec, p)
			paths = append(paths, full, full+store.PartSuffix)
		}
	}
	var failed []error
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = append(failed, err)
			continue
		}
		c.forget(p)
	}
	removeEmptyFolders(filepath.Join(c.ModelsDir(), spec.ID))
	if err := errors.Join(failed...); err != nil {
		return core.Userf(err, "Some files of %s could not be deleted. Close other programs that use them and try again.", spec.Name)
	}
	c.saveRecords()
	return nil
}

func (c *Catalog) forget(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.records, path)
}

// removable lists the files needed by the matching choices and by no other
// installed one. Choices that need exactly the same files as a matching one
// cannot be told apart on disk, so they go with it.
func (c *Catalog) removable(spec *core.ModelSpec, ch core.Choice) []string {
	have := map[string]bool{}
	for _, f := range spec.Files {
		have[f.Path] = c.look(c.inBundle(spec, f.Path), f) != absent || c.look(c.inModels(spec, f.Path), f) != absent
	}
	target, sets := map[string]bool{}, map[string]bool{}
	var others [][]string
	for _, option := range choices(spec) {
		files := neededPaths(spec, option)
		if matches(ch, option) {
			sets[strings.Join(files, "\n")] = true
			for _, p := range files {
				target[p] = true
			}
		} else if !slices.ContainsFunc(files, func(p string) bool { return !have[p] }) {
			others = append(others, files)
		}
	}
	for _, files := range others {
		if !sets[strings.Join(files, "\n")] {
			for _, p := range files {
				delete(target, p)
			}
		}
	}
	var out []string
	for p := range target {
		out = append(out, p)
	}
	return out
}

func matches(pattern, option core.Choice) bool {
	return (pattern.Variant == "" || pattern.Variant == option.Variant) &&
		(pattern.Language == "" || pattern.Language == option.Language) &&
		(pattern.Voice == "" || pattern.Voice == option.Voice) &&
		(!pattern.Cloning || option.Cloning)
}

// choices lists everything a person can pick. Designed and cloned voices are the
// choices without a voice.
func choices(spec *core.ModelSpec) []core.Choice {
	var out []core.Choice
	for _, v := range spec.Variants {
		for _, l := range spec.Languages {
			if !v.Speaks(l.Code) {
				continue
			}
			designs := spec.DesignsVoice(v.ID)
			if designs {
				out = append(out, core.Choice{Variant: v.ID, Language: l.Code})
			}
			for i := range spec.Voices {
				if !designs && spec.Voices[i].Speaks(l.Code) {
					out = append(out, core.Choice{Variant: v.ID, Language: l.Code, Voice: spec.Voices[i].ID})
				}
			}
			if spec.Capabilities.Cloning {
				out = append(out, core.Choice{Variant: v.ID, Language: l.Code, Cloning: true})
			}
		}
	}
	return out
}

func neededPaths(spec *core.ModelSpec, ch core.Choice) []string {
	var out []string
	for _, f := range spec.Needed(ch) {
		out = append(out, f.Path)
	}
	return out
}

// removeEmptyFolders works from the inside out. os.Remove refuses folders that
// still hold something, which is exactly what is wanted, so its error is not one.
func removeEmptyFolders(root string) {
	var dirs []string
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, path)
		}
		return nil
	})
	for _, d := range slices.Backward(dirs) {
		os.Remove(d)
	}
}
