package synth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/library"
)

// crash returns a copy of the history folder as it is while a clip is made.
func (l *lab) crash(format string) string {
	l.t.Helper()
	req := request("The first sentence is about this long. The second one is just as long as that. This one goes on forever and ever.")
	req.Format = format
	id, err := l.Generate(req)
	if err != nil {
		l.t.Fatal(err)
	}
	for done := 0; done < 2; time.Sleep(time.Millisecond) {
		notes, err := l.lib.Unfinished("")
		if err != nil {
			l.t.Fatal(err)
		}
		if len(notes) > 0 {
			done = len(notes[0].Clip.Sections)
		}
	}
	left := filepath.Join(l.t.TempDir(), "history")
	if err := os.CopyFS(left, os.DirFS(l.lib.Dir())); err != nil {
		l.t.Fatal(err)
	}
	l.Cancel(id)
	l.end()
	return left
}

func TestRescue(t *testing.T) {
	for _, format := range []string{"wav", "mp3"} {
		after := newLabIn(t, newLab(t).crash(format))
		if n := after.Rescue(); n != 1 {
			t.Fatal(format, n)
		}
		clips, err := after.lib.List()
		if err != nil || len(clips) != 1 {
			t.Fatal(format, clips, err)
		}
		c := clips[0]
		if !c.Partial || len(c.Sections) != 2 || c.Seconds < 1 || !strings.HasPrefix(c.Name, "Tone - Ann - The first") {
			t.Errorf("%s: %+v", format, c)
		}
		near(t, format+" length", after.load(c.Path).Seconds(), c.Seconds, 0.2)
		if got := after.workFiles(c.ID); len(got) != 3 { // two sections and the description
			t.Error(format, got)
		}
		if _, err := after.Redo(c.ID, 0, true); err != nil {
			t.Fatal(err)
		}
		if u := after.end(); u.State != core.JobDone {
			t.Errorf("%s: %+v", format, u)
		}
		if n := after.Rescue(); n != 0 {
			t.Error("found again:", n)
		}
	}
}

func TestRescueOfNothing(t *testing.T) {
	l := newLab(t)
	id := library.NewID()
	if _, err := l.lib.WorkDir(id); err != nil {
		t.Fatal(err)
	}
	if err := l.lib.Note(library.Unfinished{Clip: core.Clip{ID: id}, Sound: "clip.wav"}); err != nil {
		t.Fatal(err)
	}
	if n := l.Rescue(); n != 0 || l.workFiles(id) != nil {
		t.Error(n, l.workFiles(id))
	}
}
