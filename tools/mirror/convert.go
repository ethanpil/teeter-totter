package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/download"
)

// conversion makes files that nobody else publishes. The script is called with
// a folder that has the inputs at the same paths as in their repository, and with
// a folder for what it makes.
type conversion struct {
	Script   string  `json:"script"`
	Repo     string  `json:"repo"`
	Revision string  `json:"revision"`
	Inputs   []input `json:"inputs"`
	// Outputs gives each file that the script writes its name in the release.
	Outputs map[string]string `json:"outputs"`
}

// input is written as [path in the repository, bytes, sha256].
type input struct {
	path   string
	bytes  int64
	sha256 string
}

func (in *input) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &[]any{&in.path, &in.bytes, &in.sha256})
}

func readConversions(name string) ([]conversion, error) {
	var list []conversion
	if err := readJSON(name, &list); err != nil {
		return nil, err
	}
	for _, c := range list {
		for _, in := range c.Inputs {
			if !filepath.IsLocal(in.path) || in.bytes <= 0 || len(in.sha256) != 64 {
				return nil, fmt.Errorf("%s: %s: the input %q needs a path in the repository, its size and its sha256", name, c.Script, in.path)
			}
		}
		if !filepath.IsLocal(c.Script) || len(c.Revision) != 40 || len(c.Inputs) == 0 || len(c.Outputs) == 0 {
			return nil, fmt.Errorf("%s: %s needs a script in this folder, a full commit id, inputs and outputs", name, c.Script)
		}
	}
	return list, nil
}

// items lists the downloads that put the inputs into a folder.
func (c conversion) items(folder string) []download.Item {
	spec := &core.ModelSpec{Sources: map[string]core.Source{"hf": {Repo: c.Repo, Revision: c.Revision}}}
	var out []download.Item
	for _, in := range c.Inputs {
		out = append(out, download.Item{
			Path: filepath.Join(folder, filepath.FromSlash(in.path)), Bytes: in.bytes, SHA256: in.sha256,
			URLs: download.URLs(spec, core.File{Path: in.path, Source: "hf"}),
		})
	}
	return out
}

type converter struct {
	folder string // with the scripts
	python string
}

func (c converter) run(ctx context.Context, script, in, out string) error {
	cmd := exec.CommandContext(ctx, c.python, filepath.Join(c.folder, script), in, out)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	cmd.WaitDelay = 5 * time.Second
	// The packages that do the work have no business with our key for GitHub.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "GH_TOKEN=") || strings.HasPrefix(v, "GITHUB_TOKEN=")
	})
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", c.python, script, err)
	}
	return nil
}
