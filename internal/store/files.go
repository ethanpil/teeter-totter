package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// WriteFile replaces a file in one step: readers see the old or the new
// content, never half of it. Missing parent folders are created.
func WriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return WriteInFolder(path, data)
}

// WriteInFolder is WriteFile for a folder that somebody may delete at the same
// time. It does not bring the folder back.
func WriteInFolder(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if err == nil {
		err = tmp.Sync()
	}
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// Rename moves a file over another one. Windows refuses while a virus scanner
// or the search index still holds a new file, so it is tried for a second.
func Rename(from, to string) error {
	var err error
	for wait := 10 * time.Millisecond; wait < time.Second; wait *= 2 {
		if err = os.Rename(from, to); err == nil || !inUse(err) {
			return err
		}
		time.Sleep(wait)
	}
	return err
}

// WriteJSON writes v as an indented JSON file in one step.
func WriteJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return WriteFile(path, append(b, '\n'))
}

// DamagedError says that a JSON file could not be read completely. The file was
// renamed to Aside so that nothing in it is lost.
type DamagedError struct {
	Path, Aside string
	Cause       error
}

func (e *DamagedError) Error() string {
	return fmt.Sprintf("%s is damaged and was set aside as %s: %v", e.Path, filepath.Base(e.Aside), e.Cause)
}
func (e *DamagedError) Unwrap() error { return e.Cause }

// ReadJSON fills v from a file. A missing file gives fs.ErrNotExist. A damaged
// one is set aside and reported as *DamagedError; v then holds whatever could
// be read, so callers can carry on with defaults for the rest.
func ReadJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cause := json.Unmarshal(TrimBOM(b), v)
	if cause == nil {
		return nil
	}
	aside := fmt.Sprintf("%s.damaged-%s", path, time.Now().Format("20060102-150405"))
	if err := Rename(path, aside); err != nil {
		return errors.Join(cause, err)
	}
	return &DamagedError{Path: path, Aside: aside, Cause: cause}
}

// TrimBOM drops the byte order mark that Windows Notepad may put in front.
func TrimBOM(b []byte) []byte { return bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")) }

// IsFile reports whether a file stands where a folder should be.
func IsFile(folder string) bool {
	info, err := os.Stat(folder)
	return err == nil && !info.IsDir()
}

// TryWriting makes a file in a folder and removes it again.
func TryWriting(folder string) error {
	probe, err := os.CreateTemp(folder, ".tmp-*")
	if err != nil {
		return err
	}
	return errors.Join(probe.Close(), os.Remove(probe.Name()))
}

// SaveError turns a failed write into a sentence for people: why it failed and
// what to do. Whoever shows it says what could not be saved.
func SaveError(err error, folder string) error {
	var known *core.UserError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &known):
		return err
	case IsDiskFull(err):
		return core.Userf(err, "The disk with %s is full. Free some space and try again.", folder)
	case errors.Is(err, fs.ErrPermission), isReadOnly(err):
		return core.Userf(err, "Can't write to %s. Check its permissions.", folder)
	case IsFile(folder): // Windows would say that the folder does not exist
		return core.Userf(err, "Can't write to %s. A file has that name.", folder)
	case errors.Is(err, fs.ErrNotExist):
		return core.Userf(err, "Can't find %s. Check that its drive is connected.", folder)
	}
	return core.Userf(err, "Can't write to %s. Close other apps and try again.", folder)
}
