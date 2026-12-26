package synth

import (
	"errors"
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

// TestRescueOfAClipThatCouldNotBeSaved has the disk or the history folder refuse a
// clip when all of it is spoken.
func TestRescueOfAClipThatCouldNotBeSaved(t *testing.T) {
	inTheWay := func(c *newClip) string { return filepath.Join(filepath.Dir(c.out.path), "clip.json") }
	for name, refuse := range map[string]func(c *newClip) error{
		"end of the file": func(c *newClip) error { return c.out.file.Close() },
		"description":     func(c *newClip) error { return os.MkdirAll(filepath.Join(inTheWay(c), "x"), 0o755) },
	} {
		for _, format := range []string{"wav", "mp3"} {
			t.Run(name+"/"+format, func(t *testing.T) {
				l := newLab(t)
				req := request("The first sentence is about this long. The second sentence is about this long.")
				req.Format = format
				p, err := l.newPlan(req)
				if err != nil {
					t.Fatal(err)
				}
				rec, err := l.open(t.Context(), p, newProgress(l.opt.Notify, core.JobUpdate{}), 0, false)
				if err != nil {
					t.Fatal(err)
				}
				c, err := rec.newClip(library.NewID())
				if err != nil {
					t.Fatal(err)
				}
				if err := errors.Join(c.addSections(t.Context()), refuse(c)); err != nil {
					t.Fatal(err)
				}
				if made, err := c.save(nil); made != nil || err == nil {
					t.Fatalf("%+v %v", made, err)
				}
				if err := os.RemoveAll(inTheWay(c)); err != nil {
					t.Fatal(err)
				}
				if n := l.Rescue(); n != 1 {
					t.Fatal(n, l.workFiles(c.clip.ID))
				}
				saved, err := l.lib.Get(c.clip.ID)
				if err != nil || saved.Partial || len(saved.Sections) != 2 || !saved.Sections[1].CanRedo || saved.Trace == nil {
					t.Errorf("%+v %v", saved, err)
				}
				near(t, "length", l.load(saved.Path).Seconds(), saved.Seconds, 0.2)
			})
		}
	}
}

// TestRescueDuringTheFirstPart must not leave the working files on the disk.
func TestRescueDuringTheFirstPart(t *testing.T) {
	l := newLab(t)
	id, err := l.Generate(request("Speak forever."))
	if err != nil {
		t.Fatal(err)
	}
	for range 2000 {
		if notes, err := l.lib.Unfinished(""); err != nil || len(notes) > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	left := filepath.Join(t.TempDir(), "history")
	if err := os.CopyFS(left, os.DirFS(l.lib.Dir())); err != nil {
		t.Fatal(err)
	}
	l.Cancel(id)
	l.end()
	after := newLabIn(t, left)
	if len(after.workFiles(id)) == 0 {
		t.Fatal("nothing to clean up")
	}
	if n := after.Rescue(); n != 0 || after.workFiles(id) != nil {
		t.Error(n, after.workFiles(id))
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
