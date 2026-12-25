package app

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/store"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
)

// HistoryService works with the clips in the history folder.
type HistoryService struct{ a *App }

// HistoryInfo describes the history folder.
type HistoryInfo struct {
	Folder    string `json:"folder"`
	Bytes     int64  `json:"bytes"`
	Clips     int    `json:"clips"`
	FreeBytes int64  `json:"freeBytes"`
}

// withURL adds the address the page plays a clip from. It names the clip, never
// a path, and changes when the file does.
func withURL(c core.Clip) core.Clip {
	st, err := os.Stat(c.Path)
	if err != nil {
		if !c.Missing {
			slog.Warn("clip not found", "error", err)
		}
		return c
	}
	version := strconv.FormatInt(st.ModTime().UnixNano(), 36)
	c.URL = mediaPath + c.ID + "/" + version + strings.ToLower(filepath.Ext(c.Name))
	return c
}

// List returns all clips, newest first, without their traces.
func (s *HistoryService) List() ([]core.Clip, error) {
	clips, err := s.a.library.List()
	for i := range clips {
		clips[i] = withURL(clips[i])
	}
	return clips, err
}

// Info adds up the space the history takes.
func (s *HistoryService) Info() (HistoryInfo, error) {
	dir := s.a.library.Dir()
	use, err := s.a.library.Usage()
	if err != nil {
		return HistoryInfo{}, err
	}
	free, err := sysinfo.FreeDisk(dir)
	if err != nil {
		return HistoryInfo{}, core.Userf(err, "The history folder %s cannot be reached. If it is on a removable drive, connect the drive and try again.", dir)
	}
	return HistoryInfo{Folder: dir, Bytes: use.Bytes, Clips: use.Clips, FreeBytes: int64(free)}, nil
}

// Get returns one clip with its trace.
func (s *HistoryService) Get(id string) (core.Clip, error) {
	c, err := s.a.library.Get(id)
	if err != nil {
		return c, err
	}
	return withURL(c), nil
}

// maxLoudness is the longest clip whose loudness is measured. It is held in
// memory as a whole.
const maxLoudness = 10 * time.Minute

// Loudness returns how loud people hear a clip, in LUFS (ITU-R BS.1770-4).
func (s *HistoryService) Loudness(id string) (float64, error) {
	c, err := s.present(id)
	if err != nil {
		return 0, err
	}
	heard, err := sound.Load(c.Path, maxLoudness)
	if err != nil {
		return 0, err
	}
	const silence = -70 // the standard counts nothing below
	return max(silence, sound.Loudness(heard.PCM, heard.SampleRate)), nil
}

// Rename gives a clip's file another name.
func (s *HistoryService) Rename(id, name string) (core.Clip, error) {
	c, err := s.a.library.Rename(id, name)
	if err != nil {
		return c, err
	}
	s.a.shell.Emit(EventHistory, id)
	return withURL(c), nil
}

// Delete removes clips for good.
func (s *HistoryService) Delete(ids []string) error {
	defer s.a.shell.Emit(EventHistory, "")
	return s.a.library.Delete(ids)
}

// SaveCopy asks where to put a copy. "" means the user closed the dialog.
func (s *HistoryService) SaveCopy(id string) (string, error) {
	c, err := s.present(id)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(c.Name))
	to, err := s.a.shell.SaveFile("Save a copy", c.Name, strings.ToUpper(ext[1:])+" sound", "*"+ext)
	if err != nil || to == "" {
		return "", err
	}
	if store.SameFile(c.Path, to) {
		return "", core.Userf(nil, "This is the clip itself. Choose another name or folder for the copy.")
	}
	return to, s.a.library.Copy(s.a.ctx, id, to)
}

// present returns a clip whose file is still there.
func (s *HistoryService) present(id string) (core.Clip, error) {
	c, err := s.a.library.Get(id)
	if err == nil && c.Missing {
		err = core.Userf(nil, "%s is no longer in the history folder.", c.Name)
	}
	return c, err
}

// ShowInFolder opens the file manager with the clip selected.
func (s *HistoryService) ShowInFolder(id string) error {
	c, err := s.present(id)
	if err != nil {
		return err
	}
	return s.a.shell.ShowInFolder(c.Path)
}

// OpenFolder opens the history folder in the file manager.
func (s *HistoryService) OpenFolder() error {
	dir := s.a.library.Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return store.SaveError(err, "clips", dir)
	}
	return s.a.shell.OpenFolder(dir)
}
