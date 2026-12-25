package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const noticeFile = "NOTICE.txt"

// readNotices joins the licence texts of a model into one file. A part of its
// checksum is in the name, so that a changed text becomes a new file.
func readNotices(folder string, spec *core.ModelSpec) (asset, error) {
	folder = filepath.Join(folder, spec.ID)
	notice, err := os.ReadFile(filepath.Join(folder, noticeFile))
	if errors.Is(err, fs.ErrNotExist) {
		return asset{}, fmt.Errorf("%s has files for the release, but no %s in %s. Credit the makers there, and put the licence texts beside it", spec.ID, noticeFile, folder)
	}
	if err != nil {
		return asset{}, err
	}
	if err := checkNotice(spec, string(notice)); err != nil {
		return asset{}, fmt.Errorf("%s: %w", filepath.Join(folder, noticeFile), err)
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return asset{}, err
	}
	text := bytes.NewBuffer(notice)
	for _, e := range entries {
		if e.Name() == noticeFile || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(folder, e.Name()))
		if err != nil {
			return asset{}, err
		}
		fmt.Fprintf(text, "\n\n%s\n%s\n\n", strings.Repeat("=", 80), e.Name())
		text.Write(b)
	}
	b := bytes.ReplaceAll(text.Bytes(), []byte("\r\n"), []byte("\n"))
	sum := sha256.Sum256(b)
	digest := hex.EncodeToString(sum[:])
	return asset{name: spec.ID + "-LICENCES-" + digest[:8] + ".txt", model: spec.ID, bytes: int64(len(b)), sha256: digest, text: b}, nil
}

// checkNotice looks for the credits that would be forgotten most easily: where
// the files come from, voices with a licence of their own, and files we changed.
func checkNotice(spec *core.ModelSpec, notice string) error {
	var missing []string
	want := func(name string) {
		if !strings.Contains(notice, name) && !slices.Contains(missing, name) {
			missing = append(missing, name)
		}
	}
	for _, f := range spec.Files {
		if f.Mirror == "" {
			continue
		}
		if src, ok := spec.Sources[f.Source]; ok {
			want(src.Repo)
		}
		if len(originals(spec, f)) == 0 {
			want(f.Mirror)
		}
		for _, id := range f.Voices {
			if spec.Voice(id).Licence != "" {
				want(id)
			}
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("say something about %s", strings.Join(missing, ", "))
	}
	return nil
}

// description is the text on the page of the release.
func (inv *inventory) description() string {
	var b strings.Builder
	b.WriteString(`These are copies of the model files that Teeter Totter uses. **There is nothing to download here by hand.** The app gets what it needs by itself, from here or from Hugging Face, and checks every file.

| Model | Licence | Files | Size | Credits and licence texts |
|---|---|---|---|---|
`)
	for _, spec := range inv.models {
		var files int
		var size int64
		for _, a := range inv.assets {
			if a.model == spec.ID && a.text == nil {
				files++
				size += a.bytes
			}
		}
		notices := inv.notices[spec.ID]
		fmt.Fprintf(&b, "| [%s](%s) | %s | %d | %s | [%s](%s) |\n", spec.Name, spec.Homepage, spec.Licence.Name, files, core.Size(size), notices, publicURL(notices))
	}
	b.WriteString(`
- The models belong to their makers, who did not make or endorse these copies.
- Only files whose licence clearly allows it are copied. The app gets the others from their own source.
- Files are added here, but never replaced or removed, because older versions of the app still need them.
- How this works: [docs/MODELS.md](https://github.com/` + repository + `/blob/main/docs/MODELS.md)
`)
	return b.String()
}
