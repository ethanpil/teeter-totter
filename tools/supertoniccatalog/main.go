// Command supertoniccatalog writes catalog/supertonic.json. The sizes and
// checksums are in files.json, as Hugging Face gives them for pinned commits.
//
//	go run ./tools/supertoniccatalog
//
// With -characters it also writes the list of characters that the text check
// uses, which is made from a file of the model:
//
//	go run ./tools/supertoniccatalog -characters unicode_indexer.json
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/ethanpil/teeter-totter/tools/catalogfile"
)

// lists is the content of files.json.
type lists struct {
	Official   repository `json:"official"`
	Archive    repository `json:"archive"` // the makers' own copy, with the same files
	Compressed repository `json:"compressed"`
}

type repository struct {
	Repo     string `json:"repo"`
	Revision string `json:"revision"`
	Files    []file `json:"files"`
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
	characters := flag.String("characters", "", "unicode_indexer.json of the model")
	flag.Parse()
	if err := run(*root, *characters); err != nil {
		log.Fatal(err)
	}
}

func run(root, indexer string) error {
	content, err := build(filepath.Join(root, "tools/supertoniccatalog/files.json"))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, "catalog/supertonic.json"), content, 0o644); err != nil {
		return err
	}
	if indexer == "" {
		return nil
	}
	b, err := os.ReadFile(indexer)
	if err != nil {
		return err
	}
	table, err := characterTable(b)
	if err != nil {
		return fmt.Errorf("%s: %w", indexer, err)
	}
	return os.WriteFile(filepath.Join(root, "internal/engines/supertonic/characters.bin"), table, 0o644)
}

// build returns the model description.
func build(list string) ([]byte, error) {
	b, err := os.ReadFile(list)
	if err != nil {
		return nil, err
	}
	var l lists
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, fmt.Errorf("%s: %w", list, err)
	}
	spec := describe()
	if err := addFiles(&spec, l); err != nil {
		return nil, err
	}
	return catalogfile.Encode(spec)
}

// characterTable sets bit n when the model has a number for character n.
func characterTable(indexer []byte) ([]byte, error) {
	var numbers []int64
	if err := json.Unmarshal(indexer, &numbers); err != nil {
		return nil, err
	}
	if len(numbers) != 1<<16 {
		return nil, errors.New("want one number for each of 65536 characters")
	}
	table := make([]byte, len(numbers)/8)
	for r, n := range numbers {
		if n >= 0 {
			table[r/8] |= 1 << (r % 8)
		}
	}
	return table, nil
}
