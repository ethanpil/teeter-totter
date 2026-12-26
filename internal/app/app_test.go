package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/download"
	"github.com/ethanpil/teeter-totter/internal/library"
	"github.com/ethanpil/teeter-totter/internal/store"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
)

// fakeShell remembers events and answers dialogs with a fixed path.
type fakeShell struct {
	answer string
	opened string
	during func() // happens while a folder dialog is open

	mu     sync.Mutex
	events []string
	jobs   chan core.JobUpdate // ends of jobs
}

func (s *fakeShell) Emit(event string, data any) {
	s.mu.Lock()
	s.events = append(s.events, event)
	s.mu.Unlock()
	if u, ok := data.(core.JobUpdate); ok && slices.Contains([]core.JobState{core.JobDone, core.JobFailed, core.JobCancelled}, u.State) {
		s.jobs <- u
	}
}

func (s *fakeShell) saw(event string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.events, event)
}

func (s *fakeShell) OpenFile(_, _, _ string) (string, error)    { return s.answer, nil }
func (s *fakeShell) SaveFile(_, _, _, _ string) (string, error) { return s.answer, nil }
func (s *fakeShell) PickFolder(_, _ string) (string, error) {
	if s.during != nil {
		s.during()
	}
	return s.answer, nil
}
func (s *fakeShell) ShowInFolder(path string) error { s.opened = path; return nil }
func (s *fakeShell) OpenFolder(path string) error   { s.opened = path; return nil }
func (s *fakeShell) OpenURL(url string) error       { s.opened = url; return nil }
func (s *fakeShell) Dark() bool                     { return true }
func (s *fakeShell) Server() bool                   { return false }

func newTestApp(t *testing.T) (*App, *fakeShell) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Teeter Tötter")
	data, warnings, err := store.Open(dir)
	if err != nil || len(warnings) > 0 {
		t.Fatal(warnings, err)
	}
	write(t, filepath.Join(data.CatalogDir(), "strict.json"), `{
		"id": "strict", "name": "Strict", "engine": "piper", "sampleRate": 22050, "defaultLanguage": "en-US",
		"licence": {"name": "Own", "terms": "Be kind."},
		"languages": [{"code": "en-US", "name": "English"}],
		"variants": [{"id": "standard", "label": "Standard", "peakMemoryMB": 100, "rtf": 0.1}],
		"voices": [{"id": "v", "name": "V", "languages": ["en-US"]}],
		"files": [{"path": "v.onnx", "bytes": 10, "sha256": "`+strings.Repeat("ab", 32)+`", "urls": ["https://127.0.0.1:1/v.onnx"]}],
		"chunk": {"target": 100, "max": 200, "gap": 0.2}}`)
	if _, err := data.UpdateSettings(func(s *core.Settings) {
		s.HistoryDir, s.ModelsDir = filepath.Join(dir, "clips"), filepath.Join(dir, "models")
		s.Autoplay, s.Threads = false, 2
	}); err != nil {
		t.Fatal(err)
	}
	shell := &fakeShell{jobs: make(chan core.JobUpdate, 10)}
	a, err := New(Options{Store: data, Shell: shell, Version: "0.1.0-beta.1", Machine: sysinfo.Machine})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a, shell
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func wantUserError(t *testing.T, err error, part string) {
	t.Helper()
	var user *core.UserError
	if !errors.As(err, &user) || !strings.Contains(user.Message, part) {
		t.Errorf("want a message with %q, got %v", part, err)
	}
}

func TestTermsComeBeforeTheDownload(t *testing.T) {
	a, _ := newTestApp(t)
	choice := core.Choice{Variant: "standard", Language: "en-US", Voice: "v"}
	st, err := a.Models.Status("strict")
	if err != nil || st.TermsAccepted || len(st.Fit) != 1 {
		t.Fatalf("%+v %v", st, err)
	}
	wantUserError(t, a.Models.Download("strict", choice), "Accept the terms")
	if err := errors.Join(a.Models.AcceptTerms("strict"), a.Models.AcceptTerms("strict")); err != nil {
		t.Fatal(err)
	}

	stale := a.store.Settings()
	stale.AcceptedTerms, stale.Theme, stale.ModelsDir = nil, "dark", "/elsewhere"
	saved, err := a.Settings.Save(stale)
	if err != nil || saved.Theme != "dark" || !slices.Equal(saved.AcceptedTerms, []string{"strict"}) || saved.ModelsDir == "/elsewhere" {
		t.Errorf("%+v %v", saved, err)
	}
	if err := a.Models.Download("strict", choice); err != nil {
		t.Error(err)
	}
	if err := a.Models.CancelDownload("strict"); err != nil {
		t.Error(err)
	}
}

func TestChooseFolders(t *testing.T) {
	a, shell := newTestApp(t)
	before := a.store.Settings()
	if got, err := a.Settings.ChooseHistoryFolder(); err != nil || got.HistoryDir != before.HistoryDir {
		t.Error("closed dialog:", got, err)
	}

	shell.answer = filepath.Join(t.TempDir(), "Musik ✓")
	if got, err := a.Settings.ChooseHistoryFolder(); err != nil || got.HistoryDir != shell.answer || a.library.Dir() != shell.answer || !shell.saw(EventHistory) {
		t.Error(got, err)
	}
	info, err := a.History.Info()
	if err != nil || info.Folder != shell.answer || info.Clips != 0 || info.FreeBytes == 0 {
		t.Error(info, err)
	}

	blocked := filepath.Join(t.TempDir(), "file")
	write(t, blocked, "x")
	good := shell.answer
	shell.answer = filepath.Join(blocked, "folder")
	if got, err := a.Settings.ChooseHistoryFolder(); err == nil || got.HistoryDir != good || a.library.Dir() != good {
		t.Error("a folder that cannot be made was used:", got, err)
	}

	for _, move := range []bool{false, true} {
		shell.answer = filepath.Join(t.TempDir(), "models")
		if got, err := a.Settings.ChooseModelsFolder(move); err != nil || got.ModelsDir != shell.answer || a.catalog.ModelsDir() != shell.answer {
			t.Error(move, got, err)
		}
	}
	readOnly := t.TempDir()
	if err := os.Chmod(readOnly, 0o500); err != nil {
		t.Fatal(err)
	}
	refused := []string{blocked, readOnly}
	if store.TryWriting(readOnly) == nil { // this user, or this system, may write everywhere
		refused = refused[:1]
	}
	good = a.catalog.ModelsDir()
	for _, shell.answer = range refused {
		for _, move := range []bool{false, true} {
			got, err := a.Settings.ChooseModelsFolder(move)
			wantUserError(t, err, "Can't write to "+shell.answer)
			if got.ModelsDir != good || a.catalog.ModelsDir() != good {
				t.Error("a folder that cannot be written to was used:", move, got.ModelsDir)
			}
		}
	}
}

func TestSaveCopyOfAClipWithoutExtension(t *testing.T) {
	a, shell := newTestApp(t)
	sound := filepath.Join(t.TempDir(), "sound")
	write(t, sound, "x")
	clip, err := a.library.Add(core.Clip{ID: library.NewID()}, sound, "hello")
	if err != nil {
		t.Fatal(err)
	}
	shell.answer = filepath.Join(t.TempDir(), "copy")
	if to, err := a.History.SaveCopy(clip.ID); err != nil || to != shell.answer {
		t.Error(to, err)
	}
	if _, err := os.Stat(shell.answer); err != nil {
		t.Error(err)
	}
}

func TestDownloadsAndMovingExcludeEachOther(t *testing.T) {
	a, shell := newTestApp(t)
	if err := a.Models.AcceptTerms("strict"); err != nil {
		t.Fatal(err)
	}
	before := a.catalog.ModelsDir()
	shell.answer = filepath.Join(t.TempDir(), "models")
	idle := make(chan struct{})
	blocked := a.downloads.Start(download.Job{Model: "other", Items: func(ctx context.Context) ([]download.Item, error) {
		<-idle
		return nil, nil
	}})
	if blocked != nil {
		t.Fatal(blocked)
	}
	asked := false
	shell.during = func() { asked = true }
	_, err := a.Settings.ChooseModelsFolder(true)
	wantUserError(t, err, "Wait for the download")
	if asked {
		t.Error("asked for a folder in vain")
	}
	close(idle)
	for a.downloads.Busy("") {
		time.Sleep(time.Millisecond)
	}

	choice := core.Choice{Variant: "standard", Language: "en-US", Voice: "v"}
	shell.during = func() { // the address does not answer, so this goes on for a while
		if err := a.Models.Download("strict", choice); err != nil {
			t.Error(err)
		}
	}
	_, err = a.Settings.ChooseModelsFolder(true)
	wantUserError(t, err, "Wait for the download")
	if a.catalog.ModelsDir() != before {
		t.Error("the folder changed under a download")
	}
	if err := a.Models.CancelDownload("strict"); err != nil {
		t.Error(err)
	}

	if err := a.beginMove(); err != nil {
		t.Fatal(err)
	}
	wantUserError(t, a.Models.Download("strict", choice), "being changed")
	wantUserError(t, a.beginMove(), "being changed")
	a.endMove()
	if err := a.Models.Download("strict", choice); err != nil {
		t.Error(err)
	}
}

func TestReadText(t *testing.T) {
	a, shell := newTestApp(t)
	dir := t.TempDir()
	for _, c := range []struct{ name, content, want string }{
		{"note.txt", "\ufeffGrüße *you*", "Grüße *you*"},
		{"READ.MD", "# Title\n\nSome **bold** text.", "Title\n\nSome bold text."},
		{"old.txt", "Gr\xfc\xdfe", "Grüße"},
		{"empty.txt", "", ""},
	} {
		path := filepath.Join(dir, c.name)
		write(t, path, c.content)
		got, err := a.System.ReadText(path)
		if err != nil || got.Text != c.want || got.Name != c.name {
			t.Errorf("%s: %+v %v", c.name, got, err)
		}
	}
	write(t, filepath.Join(dir, "big.txt"), strings.Repeat("a", maxTextFile+1))
	if err := os.Mkdir(filepath.Join(dir, "folder.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"big.txt": "larger than", "folder.txt": "Use a .txt", "gone.txt": "gone.txt still exists", "x.docx": "Use a .txt",
	} {
		_, err := a.System.ReadText(filepath.Join(dir, name))
		wantUserError(t, err, want)
	}
	if got, err := a.System.OpenText(); got != nil || err != nil {
		t.Error("closed dialog:", got, err)
	}
	shell.answer = filepath.Join(dir, "note.txt")
	if got, err := a.System.OpenText(); err != nil || got.Name != "note.txt" {
		t.Error(got, err)
	}
}

func TestOpenLink(t *testing.T) {
	a, shell := newTestApp(t)
	for _, bad := range []string{"http://example.org", "file:///etc/passwd", "javascript:alert(1)", "https://", "https://me:pw@example.org", "C:\\x", "%"} {
		if err := a.System.OpenLink(bad); err == nil || shell.opened != "" {
			t.Errorf("%s was opened", bad)
		}
	}
	if err := a.System.OpenLink("https://example.org/a?b=c#d"); err != nil || shell.opened != "https://example.org/a?b=c#d" {
		t.Error(shell.opened, err)
	}
}

func (s *fakeShell) end(t *testing.T) core.JobUpdate {
	t.Helper()
	select {
	case u := <-s.jobs:
		return u
	case <-time.After(5 * time.Minute):
		t.Fatal("the job did not end")
		return core.JobUpdate{}
	}
}
