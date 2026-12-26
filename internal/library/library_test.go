package library

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

func message(err error) string {
	var u *core.UserError
	if errors.As(err, &u) {
		return u.Message
	}
	return ""
}

// add makes a clip with one kept section and the given sound.
func add(t *testing.T, l *Library, name, sound string) core.Clip {
	t.Helper()
	id := NewID()
	work, err := l.WorkDir(id)
	if err != nil {
		t.Fatal(err)
	}
	audio := filepath.Join(work, "clip.mp3")
	os.WriteFile(audio, []byte(sound), 0o600)
	os.WriteFile(l.SectionFile(id, 0), []byte("section"), 0o600)
	c, err := l.Add(core.Clip{ID: id, ModelName: "Piper", Trace: &core.JobTrace{Threads: 2}}, audio, name)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func names(t *testing.T, l *Library) string {
	t.Helper()
	clips, err := l.List()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range clips {
		n := c.Name
		if c.Missing {
			n += "!"
		}
		out = append(out, n)
	}
	return strings.Join(out, "|")
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAddListAndReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Müsic 文档")
	l := Open(dir)
	if got := names(t, l); got != "" {
		t.Fatal("new folder is not empty:", got)
	}
	a := add(t, l, `Hello: "world"?.mp3`, "one")
	b := add(t, l, "hello WORLD", "two!")
	c := add(t, l, "", "3")
	if a.Name != "Hello world.mp3" || b.Name != "hello WORLD (2).mp3" || c.Name != "Clip.mp3" {
		t.Errorf("names: %q %q %q", a.Name, b.Name, c.Name)
	}
	if content(t, a.Path) != "one" || a.Bytes != 3 || a.Trace == nil {
		t.Errorf("%+v", a)
	}
	again := Open(dir)
	if got := names(t, again); got != names(t, l) || strings.Count(got, "|") != 2 {
		t.Errorf("rebuilt list differs: %q", got)
	}
	full, err := again.Get(a.ID)
	if err != nil || full.Trace == nil || full.Path != a.Path || full.ModelName != "Piper" {
		t.Errorf("%+v %v", full, err)
	}
	if u, err := again.Usage(); err != nil || u.Clips != 3 || u.Bytes < 3+4+1+3*7 {
		t.Errorf("%+v %v", u, err)
	}
	if clips, _ := again.List(); clips[0].Trace != nil {
		t.Error("the list should not carry traces")
	}
}

func TestMissingFileKeepsItsName(t *testing.T) {
	l := Open(t.TempDir())
	a := add(t, l, "one", "first")
	os.Remove(a.Path)
	if got := names(t, l); got != "one.mp3!" {
		t.Fatal(got)
	}
	if b := add(t, l, "one", "second"); b.Name != "one (2).mp3" {
		t.Errorf("a lost clip would appear to be back: %q", b.Name)
	}
	if _, err := l.Rename(a.ID, "x"); message(err) == "" {
		t.Error("renaming a missing file:", err)
	}
	os.WriteFile(a.Path, []byte("first"), 0o600)
	if got := names(t, l); strings.Contains(got, "!") {
		t.Error("file came back but is still missing:", got)
	}
}

func TestRename(t *testing.T) {
	l := Open(t.TempDir())
	a, b := add(t, l, "one", "1"), add(t, l, "two", "2")
	for _, c := range []struct{ name, want, problem string }{
		{"three.MP3", "three.mp3", ""},
		{"Three", "Three.mp3", ""},
		{"TWO", "Three.mp3", "already exists"},
		{" ?? ", "Three.mp3", "Enter a file name"},
		{"../up", "up.mp3", ""},
	} {
		got, err := l.Rename(a.ID, c.name)
		if got.Name != c.want || !strings.Contains(message(err), c.problem) || (err == nil) != (c.problem == "") {
			t.Errorf("%q: got %q %v", c.name, got.Name, err)
		}
		if content(t, got.Path) != "1" {
			t.Errorf("%q: wrong file", c.name)
		}
	}
	reopened, err := Open(l.Dir()).Get(a.ID)
	if err != nil || reopened.Name != "up.mp3" || reopened.Trace == nil {
		t.Errorf("not recorded: %+v %v", reopened, err)
	}
	if content(t, b.Path) != "2" {
		t.Error("the other clip changed")
	}
}

func TestUpdateReplacesSound(t *testing.T) {
	l := Open(t.TempDir())
	a := add(t, l, "one", "old")
	work, _ := l.WorkDir(a.ID)
	audio := filepath.Join(work, "new.mp3")
	os.WriteFile(audio, []byte("newer"), 0o600)
	a.Seconds, a.Name = 9, "ignored"
	got, err := l.Update(a, audio)
	if err != nil || got.Name != "one.mp3" || got.Bytes != 5 || got.Seconds != 9 || content(t, got.Path) != "newer" {
		t.Errorf("%+v %v", got, err)
	}
}

func TestDeleteAndDiscard(t *testing.T) {
	l := Open(t.TempDir())
	a, b := add(t, l, "one", "1"), add(t, l, "two", "2")
	if err := l.Discard(a.ID); err == nil {
		t.Error("a finished clip was discarded")
	}
	os.Remove(b.Path) // deleting a clip whose file is gone must work
	if err := l.Delete([]string{NewID(), a.ID, b.ID}); !errors.Is(err, ErrNoClip) || !strings.Contains(message(err), "no longer") {
		t.Error("a clip that is not there:", err)
	}
	if got := names(t, l); got != "" {
		t.Error(got)
	}
	if _, err := l.Get(a.ID); message(err) == "" {
		t.Error(err)
	}
	id := NewID()
	work, _ := l.WorkDir(id)
	if err := l.Discard(id); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(work); err == nil {
		t.Error("working files left")
	}
}

func TestUnfinishedAndUntrustedDescriptions(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir)
	add(t, l, "good", "1")
	outside := filepath.Join(filepath.Dir(dir), "secret.mp3")
	for id, text := range map[string]string{
		"crashed":   "",
		"damaged":   `{"name": "x`,
		"escaping":  `{"name": "../secret.mp3"}`,
		"escaping2": `{"name": "..\\secret.mp3"}`,
		"Bad Id":    `{"name": "ok.mp3"}`,
	} {
		side := filepath.Join(dir, sideFolder, id)
		os.MkdirAll(side, 0o755)
		if text != "" {
			os.WriteFile(filepath.Join(side, clipFile), []byte(text), 0o600)
		}
	}
	if got := names(t, l); got != "good.mp3" {
		t.Error(got)
	}
	if err := l.Delete([]string{"escaping"}); err == nil {
		t.Error("deleted a clip that points to", outside)
	}
	if _, err := l.WorkDir("../../x"); err == nil {
		t.Error("bad id accepted")
	}
	if left, _ := os.ReadDir(filepath.Join(dir, sideFolder)); len(left) != 6 {
		t.Error("something was removed without being asked:", left)
	}
}

func TestUnpluggedFolder(t *testing.T) {
	drive := filepath.Join(t.TempDir(), "drive")
	os.Mkdir(drive, 0o755)
	l := Open(filepath.Join(drive, "clips"))
	add(t, l, "one", "1")
	away := drive + "-away"
	if err := os.Rename(drive, away); err != nil {
		t.Fatal(err)
	}
	if _, err := l.List(); !strings.Contains(message(err), "drive is connected") {
		t.Error("list:", err)
	}
	id := NewID()
	if _, err := l.Add(core.Clip{ID: id}, "x.mp3", "x"); !strings.Contains(message(err), "drive is connected") {
		t.Error("add:", err)
	}
	if err := os.Rename(away, drive); err != nil {
		t.Fatal(err)
	}
	if got := names(t, l); got != "one.mp3" {
		t.Error("not back:", got)
	}
}

func TestFailedAddKeepsTheSound(t *testing.T) {
	l := Open(t.TempDir())
	id := NewID()
	work, _ := l.WorkDir(id)
	audio := filepath.Join(work, "a.mp3")
	os.WriteFile(audio, []byte("precious"), 0o600)
	os.MkdirAll(filepath.Join(work, clipFile, "in the way"), 0o755)
	if _, err := l.Add(core.Clip{ID: id}, audio, "name"); message(err) == "" {
		t.Fatal("expected an error, got", err)
	}
	if content(t, audio) != "precious" {
		t.Error("sound lost")
	}
	if _, err := os.Stat(filepath.Join(l.Dir(), "name.mp3")); err == nil {
		t.Error("empty file left in the history folder")
	}
}

// TestSoundHeldByAnotherProgram has a virus scanner read the new file, which
// Windows then neither moves nor removes.
func TestSoundHeldByAnotherProgram(t *testing.T) {
	held := errors.New("in use")
	rename = func(string, string) error { return held }
	remove = func(string) error { return held }
	release := func() { rename, remove = store.Rename, os.Remove }
	t.Cleanup(release)

	l := Open(t.TempDir())
	id := NewID()
	work, err := l.WorkDir(id)
	if err != nil {
		t.Fatal(err)
	}
	audio := filepath.Join(work, "clip.mp3")
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	left := func(clip, original string, note bool) {
		t.Helper()
		if found, err := l.Unfinished("me"); err != nil || len(found) != 0 {
			t.Error("a finished clip is to be saved again:", found, err)
		}
		got, _ := os.ReadFile(filepath.Join(l.Dir(), "one.mp3"))
		kept, _ := os.ReadFile(audio)
		if string(got) != clip || string(kept) != original || exists(filepath.Join(work, workFile)) != note {
			t.Errorf("clip %q, original %q", got, kept)
		}
	}
	write(audio, "sound")
	if err := l.Note(Unfinished{Clip: core.Clip{ID: id}, Sound: "clip.mp3", Owner: "me"}); err != nil {
		t.Fatal(err)
	}
	c, err := l.Add(core.Clip{ID: id}, audio, "one")
	if err != nil || content(t, c.Path) != "sound" {
		t.Fatal(c, err)
	}
	left("sound", "sound", true)
	write(filepath.Join(work, "joined.mp3"), "newer")
	if c, err = l.Update(c, filepath.Join(work, "joined.mp3")); err != nil {
		t.Fatal(err)
	}
	left("newer", "sound", true)

	release()
	write(c.Path, "cut by somebody")
	left("cut by somebody", "sound", true)
	write(c.Path, "") // as Add leaves it when the app stops in the middle
	left("sound", "", false)

	write(audio, "sound")
	if err := l.Note(Unfinished{Clip: core.Clip{ID: id}, Sound: "clip.mp3", Owner: "me"}); err != nil {
		t.Fatal(err)
	}
	left("sound", "", false)

	write(audio, "sound")
	if err := l.Note(Unfinished{Clip: core.Clip{ID: id}, Sound: "clip.mp3", Owner: "me"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(c.Path); err != nil {
		t.Fatal(err)
	}
	left("", "", false)
}

func TestReadyOnUnwritableFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	if err := Open(filepath.Join(file, "clips")).Ready(); message(err) == "" {
		t.Error(err)
	}
	if err := Open(filepath.Join(t.TempDir(), "new")).Ready(); err != nil {
		t.Error(err)
	}
}

func TestReservedSpaceIsGivenBack(t *testing.T) {
	l := Open(t.TempDir())
	id := NewID()
	work, err := l.WorkDir(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Reserve(id, "Hello."); err != nil {
		t.Fatal(err)
	}
	if folderBytes(work) < 1<<20 {
		t.Error("nothing reserved")
	}
	audio := filepath.Join(work, "clip.mp3")
	if err := os.WriteFile(audio, []byte("sound"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Add(core.Clip{ID: id}, audio, "one"); err != nil {
		t.Fatal(err)
	}
	if left := folderBytes(work); left > 10_000 {
		t.Error("still taken:", left)
	}
}

func TestCopy(t *testing.T) {
	l := Open(t.TempDir())
	a := add(t, l, "one", "sound")
	to := filepath.Join(t.TempDir(), "copy.mp3")
	if err := l.Copy(t.Context(), a.ID, to); err != nil || content(t, to) != "sound" {
		t.Error(err)
	}
	os.Remove(a.Path)
	if err := l.Copy(t.Context(), a.ID, to); message(err) == "" {
		t.Error(err)
	}
}

func TestUnfinishedOfAnotherCopyIsLeftAlone(t *testing.T) {
	l := Open(t.TempDir())
	id := NewID()
	if _, err := l.WorkDir(id); err != nil {
		t.Fatal(err)
	}
	if err := l.Note(Unfinished{Clip: core.Clip{ID: id}, Sound: "../../clip.wav", Owner: "portable"}); err != nil {
		t.Fatal(err)
	}
	odd := NewID()
	if err := l.Note(Unfinished{Clip: core.Clip{ID: odd}, Sound: "..", Owner: "portable"}); err != nil {
		t.Fatal(err)
	}
	count := func(owner string) int {
		found, err := l.Unfinished(owner)
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range found {
			if u.Clip.ID != id || u.Sound != "clip.wav" {
				t.Errorf("%+v", u)
			}
		}
		return len(found)
	}
	if mine, other := count("portable"), count("installed"); mine != 1 || other != 0 {
		t.Error(mine, other)
	}
	old := time.Now().Add(-2 * abandonedAfter)
	if err := os.Chtimes(filepath.Join(l.side(id), workFile), old, old); err != nil {
		t.Fatal(err)
	}
	if count("installed") != 1 {
		t.Error("an old one was not found")
	}
}

func TestReadOnlyFolderIsNamedAsTheCause(t *testing.T) {
	l := Open(t.TempDir())
	c := add(t, l, "one", "1")
	if err := os.Chmod(l.dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(l.dir, 0o755) })
	if store.TryWriting(l.dir) == nil {
		t.Skip("this user, or this system, may write everywhere")
	}
	if _, err := l.Rename(c.ID, "two"); !strings.Contains(message(err), "Can't write to") {
		t.Error("rename:", err)
	}
	if err := l.Delete([]string{c.ID}); !strings.Contains(message(err), "Can't write to") {
		t.Error("delete:", err)
	}
}
