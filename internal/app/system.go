package app

import (
	"context"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/text"
	"github.com/ethanpil/teeter-totter/licences"
)

// maxTextFile is about ten long novels.
const maxTextFile = 10 << 20

// SystemService is for everything around the app: the computer, files, links.
type SystemService struct{ a *App }

// AppInfo describes this copy of the app.
type AppInfo struct {
	Version string `json:"version"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	Dark    bool   `json:"dark"`
	Server  bool   `json:"server"` // running in a browser for tests
	DataDir string `json:"dataDir"`
	Rescued int    `json:"rescued"` // clips whose finished parts were saved after a crash
}

// Info returns facts that do not change while the app runs, except Dark.
func (s *SystemService) Info() AppInfo {
	return AppInfo{
		Version: s.a.version, OS: runtime.GOOS, Arch: runtime.GOARCH,
		Dark: s.a.shell.Dark(), Server: s.a.shell.Server(), DataDir: s.a.store.Dir(),
		Rescued: s.a.rescued,
	}
}

// Machine reads the present state of the computer. The first call, which comes
// when the screen is ready, also reports hardware that has changed.
func (s *SystemService) Machine() (core.Machine, error) {
	m, err := s.a.fit.Machine()
	if err != nil {
		return m, core.Userf(err, "The memory and processor of this computer could not be read.")
	}
	s.a.announce.Do(func() {
		if s.a.fit.Changed() {
			s.a.shell.Emit(EventMachine, m)
		}
	})
	return m, nil
}

// Recheck reads memory and processor again and forgets measurements made on
// different hardware.
func (s *SystemService) Recheck() (core.Machine, error) {
	m, err := s.a.fit.Recheck()
	s.a.modelChanged("")
	return m, err
}

// TextFile is a text for the editor.
type TextFile struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// OpenText shows the open dialog; nil means it was closed. Markdown symbols are removed.
func (s *SystemService) OpenText() (*TextFile, error) {
	path, err := s.a.shell.OpenFile("Open a text file", "Text files", "*.txt;*.text;*.md;*.markdown")
	if err != nil || path == "" {
		return nil, err
	}
	return s.ReadText(path)
}

// ReadText is OpenText for a file that was dropped on the window.
func (s *SystemService) ReadText(path string) (*TextFile, error) {
	name := filepath.Base(path)
	markdown := false
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".text":
	case ".md", ".markdown":
		markdown = true
	default:
		return nil, core.Userf(nil, "Only text files (.txt and .md) can be opened.")
	}
	b, err := readLimited(path)
	if err != nil {
		return nil, err
	}
	content, err := text.Decode(b)
	if err != nil {
		return nil, err
	}
	if markdown {
		content = text.StripMarkdown(content)
	}
	return &TextFile{Name: name, Text: content}, nil
}

func readLimited(path string) ([]byte, error) {
	name := filepath.Base(path)
	st, err := os.Stat(path)
	if err != nil {
		return nil, core.Userf(err, "%s could not be opened.", name)
	}
	if !st.Mode().IsRegular() {
		return nil, core.Userf(nil, "%s is not a file.", name)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, core.Userf(err, "%s could not be opened.", name)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxTextFile+1))
	if err != nil {
		return nil, core.Userf(err, "%s could not be read.", name)
	}
	if len(b) > maxTextFile {
		return nil, core.Userf(nil, "%s is larger than %s. Split it into smaller files.", name, core.Size(maxTextFile))
	}
	return b, nil
}

// OpenLink opens a web page in the person's browser.
func (s *SystemService) OpenLink(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return core.Userf(err, "This link cannot be opened. Only https addresses are allowed.")
	}
	return s.a.shell.OpenURL(u.String())
}

// CheckUpdate is for the start of the app: it looks for a newer version once a
// day at most, and does nothing when the person has switched that off.
func (s *SystemService) CheckUpdate(ctx context.Context) (Update, error) {
	if !s.a.store.Settings().CheckUpdates {
		return Update{}, nil
	}
	return s.a.updates.daily(ctx)
}

// LookForUpdate is for the button: it always asks for the newest version.
func (s *SystemService) LookForUpdate(ctx context.Context) (Update, error) {
	return s.a.updates.now(ctx)
}

// Licences returns the texts of everything shipped with the app.
func (s *SystemService) Licences() (string, error) { return licences.Text() }

// FilesDropped is the payload of the "files:dropped" event.
type FilesDropped struct {
	Files  []string `json:"files"`
	Target string   `json:"target"`
}
