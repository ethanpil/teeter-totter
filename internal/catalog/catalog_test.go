package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

// lab is a catalog with one model whose files hold their own path as content.
type lab struct {
	*Catalog
	t    *testing.T
	spec *core.ModelSpec
	opt  Options
}

func content(f core.File) []byte { return []byte("content of " + f.Path) }

func newLab(t *testing.T, change func(*core.ModelSpec)) *lab {
	t.Helper()
	root := t.TempDir()
	spec := sample()
	if change != nil {
		change(spec)
	}
	for i := range spec.Files {
		f := &spec.Files[i]
		sum := sha256.Sum256(content(*f))
		f.Bytes, f.SHA256 = int64(len(content(*f))), hex.EncodeToString(sum[:])
	}
	writeSpec(t, filepath.Join(root, "builtin"), "tiny.json", spec)
	l := &lab{t: t, spec: spec, opt: Options{
		Builtin:      os.DirFS(filepath.Join(root, "builtin")),
		UserDir:      filepath.Join(root, "user"),
		ModelsDir:    filepath.Join(root, "modèles"),
		BundledDir:   filepath.Join(root, "bundle"),
		RecordFile:   filepath.Join(root, "verified.json"),
		EngineExists: func(string) bool { return true },
		FreeDisk:     func(string) (uint64, error) { return 1 << 40, nil },
	}}
	l.reopen()
	return l
}

func (l *lab) reopen() {
	l.t.Helper()
	c, refused, err := Open(l.t.Context(), l.opt)
	if err != nil || len(refused) != 0 {
		l.t.Fatal(refused, err)
	}
	l.Catalog = c
}

// put writes files the way a person copying them by hand would.
func (l *lab) put(root string, paths ...string) {
	l.t.Helper()
	for _, f := range l.spec.Files {
		if len(paths) > 0 && !slices.Contains(paths, f.Path) {
			continue
		}
		p := filepath.Join(root, "tiny", filepath.FromSlash(f.Path))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, content(f), 0o600); err != nil {
			l.t.Fatal(err)
		}
	}
}

func (l *lab) installed() string {
	l.t.Helper()
	st, err := l.State("tiny")
	if err != nil {
		l.t.Fatal(err)
	}
	return strings.Join(st.Installed, " ")
}

func (l *lab) refresh() (changed []string) {
	l.t.Helper()
	if err := l.Refresh(l.t.Context(), func(id string) { changed = append(changed, id) }); err != nil {
		l.t.Fatal(err)
	}
	return changed
}

func missing(t *testing.T, c *Catalog, ch core.Choice) string {
	t.Helper()
	files, err := c.Missing(t.Context(), "tiny", ch)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return strings.Join(out, " ")
}

func isUserError(err error) bool {
	var u *core.UserError
	return errors.As(err, &u)
}

var ann = core.Choice{Variant: "full", Language: "en-US", Voice: "ann"}

func TestCopiedFilesAreCheckedOnce(t *testing.T) {
	l := newLab(t, nil)
	l.put(l.opt.ModelsDir, "full.onnx", "voices/ann.bin")
	if got := l.installed(); got != "" {
		t.Error("listed before it was checked:", got)
	}
	if got := l.refresh(); len(got) != 1 {
		t.Error("changed:", got)
	}
	if got := l.installed(); got != "full.onnx voices/ann.bin" {
		t.Error(got)
	}
	l.reopen()
	if got := l.installed(); got != "full.onnx voices/ann.bin" {
		t.Error("the check was not remembered:", got)
	}
	if got := l.refresh(); len(got) != 0 {
		t.Error("checked again:", got)
	}
	if got := missing(t, l.Catalog, ann); got != "" {
		t.Error("missing:", got)
	}
}

func TestDamagedAndChangedFiles(t *testing.T) {
	l := newLab(t, nil)
	l.put(l.opt.ModelsDir)
	path := filepath.Join(l.opt.ModelsDir, "tiny", "full.onnx")
	bad := content(l.spec.Files[0])
	bad[0] = 'X'
	os.WriteFile(path, bad, 0o600)
	if got := missing(t, l.Catalog, ann); got != "full.onnx" {
		t.Error("damaged file accepted:", got)
	}
	files, err := l.Files(t.Context(), "tiny")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files("full.onnx"); !isUserError(err) {
		t.Error(err)
	}
	if got, err := files("voices/ann.bin"); err != nil || got != filepath.Join(l.opt.ModelsDir, "tiny", "voices", "ann.bin") {
		t.Error(got, err)
	}
	if _, err := files("../../etc/passwd"); err == nil {
		t.Error("unlisted file handed out")
	}
	l.put(l.opt.ModelsDir, "full.onnx") // repaired: size is the same, the date is not
	other := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	os.Chtimes(path, other, other)
	if got := missing(t, l.Catalog, ann); got != "" {
		t.Error("repaired file refused:", got)
	}
}

func TestUnreadableFileDoesNotHideTheOthers(t *testing.T) {
	l := newLab(t, nil)
	l.put(l.opt.ModelsDir)
	path := filepath.Join(l.opt.ModelsDir, "tiny", "full.onnx")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(path); err == nil {
		f.Close()
		t.Skip("this user, or this system, may read everything")
	}
	changed := 0
	if err := l.Refresh(t.Context(), func(string) { changed++ }); !isUserError(err) || changed != 1 {
		t.Error(changed, err)
	}
	if got := l.installed(); got != "small.onnx voices/ann.bin voices/bea.bin" {
		t.Error(got)
	}
}

func TestBundledFiles(t *testing.T) {
	l := newLab(t, nil)
	l.put(l.opt.BundledDir, "full.onnx", "voices/ann.bin")
	l.reopen()
	st, err := l.State("tiny")
	if err != nil || !st.Bundled || st.DiskBytes != 0 || len(st.Installed) != 2 {
		t.Errorf("%+v %v", st, err)
	}
	if got := missing(t, l.Catalog, ann); got != "" {
		t.Error("missing:", got)
	}
	if err := l.Remove("tiny", core.Choice{}); err != nil {
		t.Error(err)
	}
	if l.installed() == "" {
		t.Error("bundled files were removed")
	}
}

func TestImpossibleChoices(t *testing.T) {
	l := newLab(t, nil)
	for _, ch := range []core.Choice{{}, {Variant: "huge"}, {Variant: "full", Voice: "zoe"}, {Variant: "full", Language: "xx"}} {
		if _, err := l.Missing(t.Context(), "tiny", ch); err == nil {
			t.Errorf("%+v seems to need nothing", ch)
		}
	}
	if _, err := l.State("nope"); !isUserError(err) {
		t.Error(err)
	}
}

func TestPlanCountsPartialDownloads(t *testing.T) {
	l := newLab(t, nil)
	l.put(l.opt.ModelsDir, "voices/ann.bin")
	part := filepath.Join(l.opt.ModelsDir, "tiny", "full.onnx"+store.PartSuffix)
	os.WriteFile(part, []byte("1234"), 0o600)
	p, err := l.Plan(t.Context(), "tiny", ann)
	if err != nil || p.Files != 1 || p.Bytes != l.spec.Files[0].Bytes-4 {
		t.Errorf("%+v %v", p, err)
	}
	if st, err := l.State("tiny"); err != nil || !maps.Equal(st.Partial, map[string]int64{"full.onnx": 4}) {
		t.Errorf("%+v %v", st, err)
	}
	os.WriteFile(part, content(l.spec.Files[0]), 0o600) // complete, but nobody checked it
	if p, err := l.Plan(t.Context(), "tiny", ann); err != nil || p.Bytes != l.spec.Files[0].Bytes {
		t.Errorf("%+v %v", p, err)
	}
	job, err := l.Job("tiny", ann)
	if err != nil {
		t.Fatal(err)
	}
	items, err := job.Items(t.Context())
	if err != nil || len(items) != 1 || items[0].Path != strings.TrimSuffix(part, store.PartSuffix) || len(items[0].URLs) != 1 {
		t.Fatalf("%+v %v", items, err)
	}
	os.Rename(part, items[0].Path)
	os.WriteFile(items[0].Path, content(l.spec.Files[0]), 0o600)
	if err := job.Saved(items[0]); err != nil {
		t.Fatal(err)
	}
	if got := l.installed(); got != "full.onnx voices/ann.bin" {
		t.Error(got)
	}
}

// withCloning adds a file that only cloned voices need, and keeps the small
// variant to English.
func withCloning(s *core.ModelSpec) {
	s.Capabilities.Cloning = true
	s.Variants[1].Languages = []string{"en-US"}
	encoder := s.Files[0]
	encoder.Path, encoder.Variants, encoder.Cloning = "encoder.onnx", nil, true
	s.Files = append(s.Files, encoder)
}

func TestCloningFiles(t *testing.T) {
	l := newLab(t, withCloning)
	cloned := core.Choice{Variant: "full", Language: "fr", Cloning: true}
	for ch, want := range map[core.Choice]int{ann: 2, cloned: 2} {
		if p, err := l.Plan(t.Context(), "tiny", ch); err != nil || p.Files != want {
			t.Errorf("%+v: %+v %v, want %d files", ch, p, err, want)
		}
	}
	if _, err := l.Plan(t.Context(), "tiny", core.Choice{Variant: "small", Language: "fr"}); !isUserError(err) {
		t.Error("a variant that the language lacks:", err)
	}
	if _, err := newLab(t, nil).Plan(t.Context(), "tiny", cloned); !isUserError(err) {
		t.Error("a model that cannot clone:", err)
	}
}

func TestRemove(t *testing.T) {
	clone := func(s *core.ModelSpec) { s.Capabilities.Cloning = true }
	design := func(s *core.ModelSpec) { s.Variants[1].VoiceDesign = true }
	oneFile := func(s *core.ModelSpec) { s.Files = s.Files[:1] }
	all := []string{"full.onnx", "small.onnx", "voices/ann.bin", "voices/bea.bin"}
	for _, c := range []struct {
		name   string
		change func(*core.ModelSpec)
		have   []string
		remove core.Choice
		left   string
	}{
		{"everything", nil, all, core.Choice{}, ""},
		{"voice, other voice needs the model", nil, []string{"full.onnx", "voices/ann.bin", "voices/bea.bin"}, ann, "full.onnx voices/bea.bin"},
		{"voice still used with the other variant", nil, all, ann, "full.onnx small.onnx voices/ann.bin voices/bea.bin"},
		{"last voice takes the model along", nil, []string{"full.onnx", "voices/ann.bin"}, ann, ""},
		{"last voice, model still good for cloning", clone, []string{"full.onnx", "voices/ann.bin"}, ann, "full.onnx"},
		{"cloning only", withCloning, append([]string{"encoder.onnx"}, all...), core.Choice{Cloning: true}, strings.Join(all, " ")},
		{"last voice, encoder still there", withCloning, []string{"encoder.onnx", "full.onnx", "voices/ann.bin"}, ann, "full.onnx encoder.onnx"},
		{"variant for one language", withCloning, all, core.Choice{Variant: "small"}, "full.onnx voices/ann.bin voices/bea.bin"},
		{"whole variant keeps voices", nil, all, core.Choice{Variant: "small"}, "full.onnx voices/ann.bin voices/bea.bin"},
		{"voice that the other variant does not use", design, all, ann, "full.onnx small.onnx voices/bea.bin"},
		{"variant that designs voices", design, all, core.Choice{Variant: "small"}, "full.onnx voices/ann.bin voices/bea.bin"},
		{"any variant of one voice", nil, all, core.Choice{Voice: "bea"}, "full.onnx small.onnx voices/ann.bin"},
		{"voices share one file", oneFile, []string{"full.onnx"}, ann, ""},
		{"language", nil, all, core.Choice{Language: "fr"}, "full.onnx small.onnx voices/ann.bin"},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLab(t, c.change)
			l.put(l.opt.ModelsDir, c.have...)
			l.refresh()
			if err := l.Remove("tiny", c.remove); err != nil {
				t.Fatal(err)
			}
			if got := l.installed(); got != c.left {
				t.Errorf("left %q, want %q", got, c.left)
			}
			if _, err := os.Stat(filepath.Join(l.opt.ModelsDir, "tiny")); (err == nil) != (c.left != "") {
				t.Error("empty folders should go, others stay:", err)
			}
		})
	}
}

func TestRemoveKeepsForeignFilesButNotOldOnes(t *testing.T) {
	l := newLab(t, nil)
	folder := filepath.Join(l.opt.ModelsDir, "tiny")
	l.put(l.opt.ModelsDir)
	l.refresh()
	mine, old, part := filepath.Join(folder, "my notes.txt"), filepath.Join(folder, "old.onnx"), filepath.Join(folder, "full.onnx.part")
	for _, p := range []string{mine, old, part} {
		os.WriteFile(p, []byte("12345"), 0o600)
	}
	if err := l.Saved(old, strings.Repeat("0", 64)); err != nil { // downloaded for an earlier description
		t.Fatal(err)
	}
	var want int64 = 10
	for _, f := range l.spec.Files {
		want += f.Bytes
	}
	if st, _ := l.State("tiny"); st.DiskBytes != want {
		t.Errorf("disk use %d, want %d", st.DiskBytes, want)
	}
	if err := l.Remove("tiny", core.Choice{}); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(folder)
	if len(left) != 1 || left[0].Name() != "my notes.txt" {
		t.Error("left:", left)
	}
}

func TestMove(t *testing.T) {
	disk := t.TempDir() // the same drive as the models
	for _, c := range []struct {
		name string
		to   string
	}{{"same drive", disk}, {"other drive", otherDrive(t)}} {
		t.Run(c.name, func(t *testing.T) {
			if c.to == "" {
				t.Skip("no second file system")
			}
			l := newLab(t, nil)
			l.put(l.opt.ModelsDir)
			l.refresh()
			os.WriteFile(filepath.Join(l.opt.ModelsDir, "tiny", "full.onnx.part"), []byte("12"), 0o600)
			to := filepath.Join(c.to, "neu 模型")
			var done, total int64
			left, err := l.MoveTo(t.Context(), to, func(d, n int64) { done, total = d, n }, func() error { return nil })
			if err != nil || len(left) != 0 {
				t.Fatal(left, err)
			}
			if done != total || total == 0 {
				t.Errorf("progress ended at %d of %d", done, total)
			}
			if l.ModelsDir() != to || len(strings.Fields(l.installed())) != 4 {
				t.Error("not usable after the move:", l.ModelsDir(), l.installed())
			}
			if _, err := os.Stat(filepath.Join(to, "tiny", "full.onnx.part")); err != nil {
				t.Error("unfinished download lost")
			}
			if left, _ := os.ReadDir(l.opt.ModelsDir); len(left) != 0 {
				t.Error("old folder not empty:", left)
			}
		})
	}
}

// otherDrive returns a folder on another file system, or "".
func otherDrive(t *testing.T) string {
	if runtime.GOOS != "linux" {
		return ""
	}
	dir, err := os.MkdirTemp("/dev/shm", "tt-test-")
	if err != nil {
		return ""
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestMoveRollsBack(t *testing.T) {
	stop := errors.New("settings not saved")
	for _, c := range []struct {
		name string
		to   string
		run  func(l *lab, to string) error
	}{
		{"commit fails", t.TempDir(), func(l *lab, to string) error {
			_, err := l.MoveTo(t.Context(), to, func(int64, int64) {}, func() error { return stop })
			return err
		}},
		{"cancelled half way", t.TempDir(), func(l *lab, to string) error {
			ctx, cancel := context.WithCancel(t.Context())
			_, err := l.MoveTo(ctx, to, func(int64, int64) { cancel() }, func() error { return nil })
			return err
		}},
		{"commit fails on another drive", otherDrive(t), func(l *lab, to string) error {
			_, err := l.MoveTo(t.Context(), to, func(int64, int64) {}, func() error { return stop })
			return err
		}},
		{"other drive is full", otherDrive(t), func(l *lab, to string) error {
			l.Catalog.opt.FreeDisk = func(string) (uint64, error) { return 5, nil }
			_, err := l.MoveTo(t.Context(), to, func(int64, int64) {}, func() error { return nil })
			return err
		}},
		{"different file in the way", t.TempDir(), func(l *lab, to string) error {
			os.MkdirAll(filepath.Join(to, "tiny", "voices"), 0o755)
			os.WriteFile(filepath.Join(to, "tiny", "voices", "ann.bin"), []byte("not ours"), 0o600)
			_, err := l.MoveTo(t.Context(), to, func(int64, int64) {}, func() error { return nil })
			os.Remove(filepath.Join(to, "tiny", "voices", "ann.bin"))
			removeEmptyFolders(filepath.Join(to, "tiny"))
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.to == "" {
				t.Skip("no second file system")
			}
			l := newLab(t, nil)
			l.put(l.opt.ModelsDir)
			l.refresh()
			if err := c.run(l, c.to); err == nil {
				t.Fatal("no error")
			}
			if l.ModelsDir() != l.opt.ModelsDir || len(strings.Fields(l.installed())) != 4 {
				t.Error("not put back:", l.installed())
			}
			if left, _ := os.ReadDir(c.to); len(left) != 0 {
				t.Error("left in the new folder:", left)
			}
		})
	}
}

func TestMoveRefusesBadFolders(t *testing.T) {
	l := newLab(t, nil)
	l.put(l.opt.ModelsDir)
	for _, to := range []string{"relative", l.opt.ModelsDir, l.opt.ModelsDir + string(filepath.Separator), filepath.Join(l.opt.ModelsDir, "sub"), filepath.Dir(l.opt.ModelsDir)} {
		if _, err := l.MoveTo(t.Context(), to, func(int64, int64) {}, func() error { return nil }); !isUserError(err) {
			t.Errorf("%q: %v", to, err)
		}
	}
}

func TestMoveOntoTheSameFiles(t *testing.T) {
	l := newLab(t, nil)
	l.put(l.opt.ModelsDir)
	to := t.TempDir()
	l.put(to, "full.onnx") // copied there by hand earlier
	if _, err := l.MoveTo(t.Context(), to, func(int64, int64) {}, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	l.refresh()
	if got := l.installed(); len(strings.Fields(got)) != 4 {
		t.Error(got)
	}
	if left, _ := os.ReadDir(l.opt.ModelsDir); len(left) != 0 {
		t.Error("old folder not empty:", left)
	}
}

func TestDamagedRecordFileIsNotFatal(t *testing.T) {
	for _, damaged := range []string{"{", "null"} {
		l := newLab(t, nil)
		l.put(l.opt.ModelsDir)
		os.WriteFile(l.opt.RecordFile, []byte(damaged), 0o600)
		l.reopen()
		l.refresh()
		if got := l.installed(); len(strings.Fields(got)) != 4 {
			t.Errorf("%s: %s", damaged, got)
		}
	}
}
