// Command phononcatalog writes catalog/phonon.json. The sizes and checksums are
// in files.json: those of the makers as Hugging Face gives them for a pinned
// commit, and those of the files that tools/convert/phonon.py makes.
//
//	go run ./tools/phononcatalog
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/tools/catalogfile"
)

type list struct {
	Model     repository `json:"model"`
	Voices    repository `json:"voices"`
	Converted []file     `json:"converted"`
}

type repository struct {
	core.Source
	Files []file `json:"files"`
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
	content, err := build(filepath.Join(root, "tools/phononcatalog/files.json"))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "catalog/phonon.json"), content, 0o644)
}

// build returns the model description.
func build(name string) ([]byte, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var src list
	if err := json.Unmarshal(b, &src); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	spec := describe()
	if err := addFiles(&spec, src); err != nil {
		return nil, err
	}
	return catalogfile.Encode(spec)
}
