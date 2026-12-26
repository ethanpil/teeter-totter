package store

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unicode/utf8"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func open(t *testing.T, dir string) (*Store, []error) {
	t.Helper()
	s, warnings, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s, warnings
}

func TestUserDataDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("expects slashes")
	}
	home := func() (string, error) { return "/home/josé", nil }
	for _, c := range []struct{ goos, key, value, want string }{
		{"windows", "LOCALAPPDATA", "/local", "/local/Teeter Totter"},
		{"darwin", "XDG_DATA_HOME", "/ignored", "/home/josé/Library/Application Support/Teeter Totter"},
		{"linux", "XDG_DATA_HOME", "/xdg", "/xdg/teeter-totter"},
		{"linux", "XDG_DATA_HOME", "relative", "/home/josé/.local/share/teeter-totter"},
	} {
		env := func(k string) string {
			if k == c.key {
				return c.value
			}
			return ""
		}
		if got, err := userDataDir(c.goos, env, home); got != c.want || err != nil {
			t.Errorf("%s: got %q %v, want %q", c.goos, got, err, c.want)
		}
	}
	if _, err := userDataDir("windows", func(string) string { return "" }, home); err == nil {
		t.Error("missing LOCALAPPDATA must be an error")
	}
}

func TestSettingsSurviveRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "données 文档")
	s, warnings := open(t, dir)
	if len(warnings) != 0 {
		t.Fatal(warnings)
	}
	first := s.Settings()
	if first.ModelsDir != filepath.Join(dir, "models") || !filepath.IsAbs(first.HistoryDir) || first.Pronunciations == nil {
		t.Errorf("bad defaults: %+v", first)
	}
	history := filepath.Join(t.TempDir(), "clips")
	saved, err := s.UpdateSettings(func(v *core.Settings) {
		v.Theme = "purple"
		v.MP3Bitrate = 192
		v.Threads = -3
		v.HistoryDir = history
		v.ModelsDir = "relative/folder"
		v.Autoplay = false
		v.Pronunciations = []core.Pronunciation{{Word: "GIF", Say: "jif"}, {Word: " "}}
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Theme != "auto" || saved.Threads != 0 || saved.ModelsDir != first.ModelsDir || len(saved.Pronunciations) != 1 {
		t.Errorf("not normalised: %+v", saved)
	}
	again, _ := open(t, dir)
	if v := again.Settings(); v.MP3Bitrate != 192 || v.Autoplay || v.HistoryDir != history || v.Pronunciations[0].Say != "jif" {
		t.Errorf("lost: %+v", v)
	}
}

func TestStandardModelsFolderMovesWithTheData(t *testing.T) {
	root := t.TempDir()
	open(t, filepath.Join(root, "a"))
	if err := os.Rename(filepath.Join(root, "a"), filepath.Join(root, "b")); err != nil {
		t.Fatal(err)
	}
	s, _ := open(t, filepath.Join(root, "b"))
	if got, want := s.Settings().ModelsDir, filepath.Join(root, "b", "models"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSettingsCopyIsPrivate(t *testing.T) {
	s, _ := open(t, t.TempDir())
	s.UpdateSettings(func(v *core.Settings) { v.AcceptedTerms = []string{"supertonic"} })
	s.Settings().AcceptedTerms[0] = "changed"
	if got := s.Settings().AcceptedTerms[0]; got != "supertonic" {
		t.Error("callers can change the stored settings:", got)
	}
}

func TestDamagedSettings(t *testing.T) {
	for name, c := range map[string]struct {
		text    string
		bitrate int
	}{
		"cut off":    {`{"mp3Bitrate": 192, "tid`, 128},
		"empty":      {``, 128},
		"wrong type": {`{"theme": 7, "mp3Bitrate": 192}`, 192}, // the rest is still used
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			os.WriteFile(filepath.Join(dir, "settings.json"), []byte(c.text), 0o600)
			s, warnings := open(t, dir)
			var damaged *DamagedError
			if len(warnings) != 1 || !errors.As(warnings[0], &damaged) {
				t.Fatal("no warning:", warnings)
			}
			if kept, _ := os.ReadFile(damaged.Aside); string(kept) != c.text {
				t.Errorf("damaged file not kept: %q", kept)
			}
			if v := s.Settings(); v.MP3Bitrate != c.bitrate || v.Theme != "auto" {
				t.Errorf("%+v", v)
			}
		})
	}
}

func TestSettingsWithByteOrderMark(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte("\xef\xbb\xbf"+`{"theme":"dark"}`), 0o600)
	s, warnings := open(t, dir)
	if len(warnings) != 0 || s.Settings().Theme != "dark" {
		t.Error(warnings, s.Settings().Theme)
	}
}

func TestUIState(t *testing.T) {
	s, _ := open(t, t.TempDir())
	if v, err := s.UIState(); v != "{}" || err != nil {
		t.Error(v, err)
	}
	const state = `{"draft":"Ça va? 你好"}`
	if err := s.SaveUIState(state); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveUIState("{broken"); err == nil {
		t.Error("invalid JSON accepted")
	}
	if v, err := s.UIState(); v != state || err != nil {
		t.Error(v, err)
	}
	os.WriteFile(s.uiStateFile(), []byte("{broken"), 0o600)
	if v, err := s.UIState(); v != "{}" || err != nil {
		t.Error(v, err)
	}
}

func TestOpenRefusesUnusableFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	_, _, err := Open(filepath.Join(file, "data"))
	var u *core.UserError
	if !errors.As(err, &u) {
		t.Error("want a message for people, got", err)
	}
}

func TestWriteFileLeavesOldContentOnFailure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "folder")
	os.MkdirAll(filepath.Join(target, "full"), 0o755) // a folder cannot be replaced by a file
	if err := WriteFile(target, []byte("x")); err == nil {
		t.Fatal("expected an error")
	}
	left, _ := os.ReadDir(dir)
	if len(left) != 1 {
		t.Error("temporary file left behind:", left)
	}
}

func TestCopyFileCancelled(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "a"), filepath.Join(dir, "sub", "b")
	os.WriteFile(from, make([]byte, 3<<20), 0o600)
	ctx, cancel := context.WithCancel(t.Context())
	err := CopyFile(ctx, from, to, func(int) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(filepath.Dir(to)); len(left) != 0 {
		t.Error("left behind:", left)
	}
}

func TestSaveErrorSaysWhatToDo(t *testing.T) {
	keep := core.Userf(nil, "known")
	for _, c := range []struct {
		err  error
		want string
	}{
		{&fs.PathError{Op: "write", Err: diskFull}, "The disk with D:\\Clips is full"},
		{fs.ErrPermission, "Can't write to D:\\Clips. Check"},
		{fs.ErrNotExist, "drive is connected"},
		{errors.New("odd"), "Close other apps"},
		{keep, "known"},
	} {
		var u *core.UserError
		if err := SaveError(c.err, "D:\\Clips"); !errors.As(err, &u) || !strings.Contains(u.Message, c.want) {
			t.Errorf("%v: %v", c.err, err)
		}
	}
	file := filepath.Join(t.TempDir(), "file")
	err := os.WriteFile(filepath.Join(file, "x"), nil, 0o600)
	if errors.Join(os.WriteFile(file, nil, 0o600), os.MkdirAll(file, 0o700)) == nil || err == nil {
		t.Fatal("a file must be in the way")
	}
	if err := SaveError(err, file); !strings.Contains(err.Error(), "A file has that name") {
		t.Error(err)
	}
	if SaveError(nil, "y") != nil {
		t.Error("no error must stay no error")
	}
}

var diskFull = func() error {
	if runtime.GOOS == "windows" {
		return syscall.Errno(112)
	}
	return syscall.ENOSPC
}()

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"Hello, world":         "Hello, world",
		"a/b\\c:d*e?f\"g<h>|i": "a b c d e f g h i",
		"  .hidden. . ":        "hidden",
		"line\none\ttab\x00":   "line one tab",
		"CON":                  "_CON",
		"nul.txt":              "_nul.txt",
		"Console":              "Console",
		"Cafe\u0301 déjà":      "Café déjà",
		"zero\u200bwidth":      "zerowidth",
		"می\u200cخواهم":        "می\u200cخواهم",
		"???":                  "",
		"bad\xffbyte":          "badbyte",
	} {
		if got := CleanName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	long := CleanName(strings.Repeat("你好 ", 100))
	if len(long) > maxName || !utf8.ValidString(long) || len(long) < maxName-4 {
		t.Errorf("%d bytes: %q", len(long), long)
	}
}

func TestReadJSONMissing(t *testing.T) {
	var v json.RawMessage
	if err := ReadJSON(filepath.Join(t.TempDir(), "none"), &v); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
}

// TestWriteInFolder must not bring back a folder that was deleted.
func TestWriteInFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Stimme ✓")
	file := filepath.Join(dir, "a.bin")
	if err := WriteInFolder(file, []byte("a")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("without the folder: %v", err)
	}
	if err := WriteFile(file, []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := WriteInFolder(file, []byte("b")); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "b" {
		t.Errorf("%q %v", b, err)
	}
}
