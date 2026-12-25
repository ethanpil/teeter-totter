// Command chatterboxcatalog writes catalog/chatterbox.json. The sizes and checksums are
// in files.json, as Hugging Face gives them for a pinned commit. The converted files
// are made by tools/convert/chatterbox.py.
//
//	go run ./tools/chatterboxcatalog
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

type repository struct {
	Repo     string `json:"repo"`
	Revision string `json:"revision"`
	Files    []file `json:"files"`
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
	content, err := build(filepath.Join(root, "tools/chatterboxcatalog/files.json"))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "catalog/chatterbox.json"), content, 0o644)
}

// build returns the model description.
func build(list string) ([]byte, error) {
	b, err := os.ReadFile(list)
	if err != nil {
		return nil, err
	}
	var src repository
	if err := json.Unmarshal(b, &src); err != nil {
		return nil, fmt.Errorf("%s: %w", list, err)
	}
	spec := describe()
	addFiles(&spec, src)
	return catalogfile.Encode(spec)
}
