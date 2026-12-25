// Command stylettscatalog writes catalog/kokoro.json and catalog/kitten.json, and
// scripts/bundled-models.json with the files that come with the installer. The
// sizes and checksums are in files.json, as Hugging Face gives them for a pinned
// commit.
//
//	go run ./tools/stylettscatalog
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/tools/catalogfile"
)

type repository struct {
	Repo     string `json:"repo"`
	Revision string `json:"revision"`
	Files    []file `json:"files"`
	// Own lists files that tools/convert makes, so that only our models release has
	// them. What needs them is left out of the catalog until OwnPublished is true.
	Own          []file `json:"own"`
	OwnPublished bool   `json:"ownPublished"`
}

// file is written as [path in the repository, bytes, sha256].
type file struct {
	Path   string
	Bytes  int64
	SHA256 string
}

func (f *file) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &[]any{&f.Path, &f.Bytes, &f.SHA256})
}

func main() {
	log.SetFlags(0)
	root := flag.String("root", ".", "folder of the project")
	flag.Parse()
	if err := run(*root); err != nil {
		log.Fatal(err)
	}
}

func run(root string) error {
	outputs, err := build(filepath.Join(root, "tools/stylettscatalog/files.json"))
	if err != nil {
		return err
	}
	for name, content := range outputs {
		if err := os.WriteFile(filepath.Join(root, name), content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// build returns the content of every file to write, by its path in the project.
func build(list string) (map[string][]byte, error) {
	b, err := os.ReadFile(list)
	if err != nil {
		return nil, err
	}
	var src struct{ Kokoro, Kitten repository }
	if err := json.Unmarshal(b, &src); err != nil {
		return nil, fmt.Errorf("%s: %w", list, err)
	}
	kokoro, err := kokoroSpec(src.Kokoro)
	if err != nil {
		return nil, err
	}
	kitten, err := kittenSpec(src.Kitten)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	if out["catalog/kokoro.json"], err = catalogfile.Encode(kokoro); err != nil {
		return nil, err
	}
	if out["catalog/kitten.json"], err = catalogfile.Encode(kitten); err != nil {
		return nil, err
	}
	files, err := json.MarshalIndent(bundled(&kitten), "", "  ")
	if err != nil {
		return nil, err
	}
	out["scripts/bundled-models.json"] = append(files, '\n')
	return out, nil
}

type bundledFile struct {
	Model  string `json:"model"` // the file belongs in <bundled folder>/<model>/<path>
	Path   string `json:"path"`
	URL    string `json:"url"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// bundled lists what Kitten needs to speak English in its recommended version.
func bundled(spec *core.ModelSpec) []bundledFile {
	choice := core.Choice{Language: spec.DefaultLanguage}
	for _, v := range spec.Variants {
		if v.Recommended {
			choice.Variant = v.ID
		}
	}
	var out []bundledFile
	for _, f := range spec.Needed(choice) {
		s := spec.Sources[f.Source]
		remote := f.Remote
		if remote == "" {
			remote = f.Path
		}
		out = append(out, bundledFile{
			Model: spec.ID, Path: f.Path, Bytes: f.Bytes, SHA256: f.SHA256,
			URL: "https://huggingface.co/" + s.Repo + "/resolve/" + s.Revision + "/" + remote,
		})
	}
	return out
}

func convert(f file, prefix string) core.File {
	return core.File{
		Path: f.Path, Bytes: f.Bytes, SHA256: f.SHA256, Source: "hf",
		Mirror: prefix + strings.ReplaceAll(strings.ReplaceAll(f.Path, "/", "-"), "kitten_tts_2_nano_", ""),
	}
}

func speed(warning string) core.Control {
	return core.Control{
		ID: "speed", Label: "Speed", Type: "range", Shared: "speed",
		Help: "1 is the voice's normal pace, and 2 is twice as fast. " + warning,
		Min:  0.5, Max: 2, Step: 0.05, Default: 1, Unit: "x",
	}
}

func partLength(most, usual float64, help string) core.Control {
	return core.Control{
		ID: "part_length", Label: "Longest part", Type: "range", Advanced: true, Help: help,
		Min: 50, Max: most, Step: 10, Default: usual, Unit: "sounds",
	}
}
