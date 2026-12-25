package app

import (
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/ethanpil/teeter-totter/internal/library"
	"github.com/ethanpil/teeter-totter/internal/store"
)

// keptPreviews is enough to compare several takes in two models.
const keptPreviews = 12

// previews are the sound files of VoiceService.Preview. The page may play the
// last few of them again; older ones are deleted.
type previews struct {
	dir string

	mu  sync.Mutex
	ids []string // oldest first
}

// clear deletes all files, also those that an earlier run left behind.
func (p *previews) clear() {
	if err := os.RemoveAll(p.dir); err != nil {
		slog.Warn("previews not deleted", "error", err)
	}
}

func (p *previews) path(id string) string { return filepath.Join(p.dir, id+".wav") }

// add has a file made and returns its address.
func (p *previews) add(speak func(path string) error) (string, error) {
	if err := os.MkdirAll(p.dir, 0o755); err != nil {
		return "", store.SaveError(err, "the preview", p.dir)
	}
	id := library.NewID()
	if err := speak(p.path(id)); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ids = append(p.ids, id); len(p.ids) > keptPreviews {
		if err := os.Remove(p.path(p.ids[0])); err != nil { // Close tries again
			slog.Warn("old preview not deleted", "error", err)
		}
		p.ids = p.ids[1:]
	}
	return previewsPath + id + ".wav", nil
}

// file returns the path of a preview that is still there.
func (p *previews) file(id string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !slices.Contains(p.ids, id) {
		return "", fs.ErrNotExist
	}
	return p.path(id), nil
}
