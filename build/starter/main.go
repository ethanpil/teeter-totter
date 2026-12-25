// Command starter downloads the model files that ship with the app, as listed in
// scripts/bundled-models.json, to third_party/models. Files that are already
// there are only checked.
//
//	go run ./build/starter
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
)

type file struct {
	Model  string `json:"model"`
	Path   string `json:"path"`
	URL    string `json:"url"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func main() {
	log.SetFlags(0)
	list := flag.String("list", "scripts/bundled-models.json", "`file` with the list")
	out := flag.String("out", "third_party/models", "target `folder`")
	flag.Parse()
	if err := run(*list, *out); err != nil {
		log.Fatal(err)
	}
}

func run(list, out string) error {
	b, err := os.ReadFile(list)
	if err != nil {
		return err
	}
	var files []file
	if err := json.Unmarshal(b, &files); err != nil {
		return fmt.Errorf("%s: %w", list, err)
	}
	for _, f := range files {
		path := filepath.Join(out, f.Model, filepath.FromSlash(f.Path))
		err := f.check(path)
		if errors.Is(err, fs.ErrNotExist) {
			err = f.fetch(path)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		fmt.Println(path)
	}
	return nil
}

func (f file) check(path string) error {
	r, err := os.Open(path)
	if err != nil {
		return err
	}
	defer r.Close()
	return f.copyTo(io.Discard, r)
}

// copyTo copies the content and compares it with the list.
func (f file) copyTo(w io.Writer, r io.Reader) error {
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, sum), io.LimitReader(r, f.Bytes+1))
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); n != f.Bytes || got != f.SHA256 {
		return fmt.Errorf("wrong content (%d bytes, sha256 %s); delete it and try again", n, got)
	}
	return nil
}

func (f file) fetch(path string) (err error) {
	resp, err := http.Get(f.URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", f.URL, resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	part := path + ".part"
	w, err := os.Create(part)
	if err != nil {
		return err
	}
	if err := errors.Join(f.copyTo(w, resp.Body), w.Close()); err != nil {
		return errors.Join(err, os.Remove(part))
	}
	return os.Rename(part, path)
}
