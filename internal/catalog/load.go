package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

const maxSpecBytes = 8 << 20

// parse reads one description. Unknown fields are refused, because they are
// nearly always typing mistakes that would otherwise go unnoticed.
func parse(b []byte) (*core.ModelSpec, error) {
	dec := json.NewDecoder(bytes.NewReader(store.TrimBOM(b)))
	dec.DisallowUnknownFields()
	spec := &core.ModelSpec{}
	if err := dec.Decode(spec); err != nil {
		return nil, jsonError(b, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("there is more text after the closing bracket")
	}
	spec.Custom = false
	return spec, Validate(spec)
}

func jsonError(b []byte, err error) error {
	var syntax *json.SyntaxError
	var wrong *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		return fmt.Errorf("line %d: %w", lineOf(b, syntax.Offset), err)
	case errors.As(err, &wrong):
		return fmt.Errorf("line %d: %s cannot be a %s", lineOf(b, wrong.Offset), wrong.Field, wrong.Value)
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return errors.New("the file ends too early")
	}
	return errors.New(strings.TrimPrefix(err.Error(), "json: "))
}

func lineOf(b []byte, offset int64) int {
	return 1 + bytes.Count(b[:min(max(offset, 0), int64(len(b)))], []byte("\n"))
}

// readFolder parses every .json file of a folder. Files that cannot be used are
// described in refused.
func readFolder(fsys fs.FS) (specs []*core.ModelSpec, refused []string, err error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.EqualFold(path.Ext(name), ".json") || strings.HasPrefix(name, ".") {
			continue
		}
		spec, err := readSpec(fsys, name)
		if err != nil {
			refused = append(refused, refusal(name, err))
			continue
		}
		specs = append(specs, spec)
	}
	return specs, refused, nil
}

func refusal(name string, err error) string {
	return name + ": " + strings.ReplaceAll(err.Error(), "\n", "; ")
}

func readSpec(fsys fs.FS, name string) (*core.ModelSpec, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSpecBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxSpecBytes {
		return nil, fmt.Errorf("larger than %s", core.Size(maxSpecBytes))
	}
	return parse(b)
}

// loadAll reads the built-in descriptions and the user's own.
func loadAll(builtin fs.FS, userDir string, engineExists func(string) bool) (specs []*core.ModelSpec, refused []string, err error) {
	specs, refused, err = readFolder(builtin)
	if err != nil {
		return nil, nil, fmt.Errorf("catalog: built-in models: %w", err)
	}
	own, bad, err := readFolder(os.DirFS(userDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		bad = append(bad, refusal(userDir, err))
	}
	refused = append(refused, bad...)
	for _, s := range own {
		switch {
		case slices.ContainsFunc(specs, func(o *core.ModelSpec) bool { return o.ID == s.ID }):
			refused = append(refused, fmt.Sprintf("%s: another model already has the id %q; choose a different id", s.Name, s.ID))
		case !engineExists(s.Engine):
			refused = append(refused, fmt.Sprintf("%s: this version of the app has no engine %q", s.Name, s.Engine))
		default:
			s.Custom = true
			specs = append(specs, s)
		}
	}
	slices.SortStableFunc(specs, func(a, b *core.ModelSpec) int {
		if a.Order != b.Order {
			return a.Order - b.Order
		}
		return strings.Compare(a.Name, b.Name)
	})
	return specs, refused, nil
}
