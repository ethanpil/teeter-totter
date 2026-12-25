// Command qwencatalog writes catalog/qwen.json. The sizes and checksums are in
// files.json, as Hugging Face gives them for pinned commits. The converted files are
// made by tools/convert/qwen.py.
//
//	go run ./tools/qwencatalog
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/ethanpil/teeter-totter/tools/catalogfile"
)

// repository has the files of one version.
type repository struct {
	ID       string `json:"id"` // of the version
	Repo     string `json:"repo"`
	Revision string `json:"revision"`
	// Shared files are the same in all versions, and stored once.
	Shared []file `json:"shared"`
	Files  []file `json:"files"`
	// Converted files are made from the others, and only our own copy has them.
	Converted []file `json:"converted"`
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
	content, err := build(filepath.Join(root, "tools/qwencatalog/files.json"))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "catalog/qwen.json"), content, 0o644)
}

// build returns the model description.
func build(list string) ([]byte, error) {
	b, err := os.ReadFile(list)
	if err != nil {
		return nil, err
	}
	var sources []repository
	if err := json.Unmarshal(b, &sources); err != nil {
		return nil, fmt.Errorf("%s: %w", list, err)
	}
	spec := describe()
	addFiles(&spec, sources)
	return catalogfile.Encode(spec)
}
