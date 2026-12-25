package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/catalog"
	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/download"
)

// Limits of a GitHub release.
const (
	maxAssets = 1000
	maxBytes  = 2<<30 - 1
)

// asset is one file of the release.
type asset struct {
	name   string
	model  string
	bytes  int64
	sha256 string
	urls   []string // where the original is
	text   []byte   // the content of notices, which are written here
}

// inventory is everything the release should have.
type inventory struct {
	models      []*core.ModelSpec // those with files in the release
	assets      []asset           // notices first, so that no model is there without its licence
	notices     map[string]string // names of the notices, by model
	conversions []conversion
}

// readInventory reads the project and refuses whatever must not be published.
func readInventory(root string) (*inventory, error) {
	specs, err := readCatalog(filepath.Join(root, "catalog"))
	if err != nil {
		return nil, err
	}
	conversions, err := readConversions(filepath.Join(root, "tools/convert/conversions.json"))
	if err != nil {
		return nil, err
	}
	files, err := collect(specs, conversions)
	if err != nil {
		return nil, err
	}
	inv := &inventory{conversions: conversions, notices: map[string]string{}}
	for _, spec := range specs {
		if !slices.ContainsFunc(files, func(a asset) bool { return a.model == spec.ID }) {
			continue
		}
		n, err := readNotices(filepath.Join(root, "tools/mirror/notices"), spec)
		if err != nil {
			return nil, err
		}
		inv.models = append(inv.models, spec)
		inv.assets = append(inv.assets, n)
		inv.notices[spec.ID] = n.name
	}
	inv.assets = append(inv.assets, files...)
	if n := len(inv.assets); n > maxAssets {
		return nil, fmt.Errorf("%d files: a release holds at most %d", n, maxAssets)
	}
	return inv, nil
}

func readCatalog(folder string) ([]*core.ModelSpec, error) {
	names, err := filepath.Glob(filepath.Join(folder, "*.json"))
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no models in %s: use -root to name the folder of the project", folder)
	}
	var specs []*core.ModelSpec
	for _, name := range names {
		spec := &core.ModelSpec{}
		if err := readJSON(name, spec); err != nil {
			return nil, err
		}
		if err := catalog.Validate(spec); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		specs = append(specs, spec)
	}
	slices.SortStableFunc(specs, func(a, b *core.ModelSpec) int { return a.Order - b.Order })
	return specs, nil
}

func readJSON(name string, v any) error {
	b, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// collect lists the files of all models, each name once, and every reason why
// they cannot be published as they are.
func collect(specs []*core.ModelSpec, conversions []conversion) ([]asset, error) {
	var assets []asset
	var problems []error
	made := map[string]bool{}
	for _, c := range conversions {
		for _, name := range c.Outputs {
			made[name] = true
		}
	}
	seen := map[string]asset{}
	for _, spec := range specs {
		for _, f := range spec.Files {
			if f.Mirror == "" {
				continue
			}
			a := asset{name: f.Mirror, model: spec.ID, bytes: f.Bytes, sha256: f.SHA256, urls: originals(spec, f)}
			if err := errors.Join(checkName(a.name), checkSize(a), checkLicence(spec, f), checkOrigin(a, made)); err != nil {
				problems = append(problems, fmt.Errorf("%s, %s: %w", spec.ID, f.Path, err))
				continue
			}
			key := strings.ToLower(a.name)
			old, listed := seen[key]
			switch {
			case !listed:
				seen[key] = a
				assets = append(assets, a)
			case old.name != a.name || old.sha256 != a.sha256 || old.bytes != a.bytes:
				problems = append(problems, fmt.Errorf("%s, %s: the name %s is already used for another file of %s", spec.ID, f.Path, a.name, old.model))
			}
		}
	}
	for name := range made {
		if _, used := seen[strings.ToLower(name)]; !used {
			problems = append(problems, fmt.Errorf("conversions.json makes %s, which the catalog does not use", name))
		}
	}
	return assets, errors.Join(problems...)
}

// originals lists the addresses of a file other than our own copy.
func originals(spec *core.ModelSpec, f core.File) []string {
	f.Mirror = ""
	return download.URLs(spec, f)
}

// GitHub silently renames files with other characters, and the app would not
// find them.
var plainName = regexp.MustCompile(`^[A-Za-z0-9]+([._-]+[A-Za-z0-9]+)*$`)

func checkName(name string) error {
	if !plainName.MatchString(name) || strings.Contains(name, "..") {
		return fmt.Errorf("the name %q can only have letters, digits, and single dots, hyphens and underscores between them", name)
	}
	return nil
}

func checkSize(a asset) error {
	if a.bytes > maxBytes {
		return fmt.Errorf("%d bytes is too large: GitHub takes files below 2 GiB", a.bytes)
	}
	return nil
}

// checkLicence refuses files that belong to a voice or model that is not free
// for every use, or whose licence is not clear.
func checkLicence(spec *core.ModelSpec, f core.File) error {
	if spec.Licence.NonCommercial {
		return errors.New("the licence of the model forbids commercial use, so it cannot be copied")
	}
	for _, id := range f.Voices {
		if v := spec.Voice(id); v.NonCommercial || v.LicenceUnsure {
			return fmt.Errorf("the licence of the voice %s is not clearly free for every use, so the file cannot be copied", id)
		}
	}
	return nil
}

func checkOrigin(a asset, made map[string]bool) error {
	switch {
	case len(a.urls) == 0 && !made[a.name]:
		return errors.New("the file has no source, and tools/convert/conversions.json does not make it")
	case len(a.urls) > 0 && made[a.name]:
		return errors.New("the file has a source, but tools/convert/conversions.json makes it too")
	}
	return nil
}
