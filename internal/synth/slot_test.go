package synth

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func TestMissingFileIsNoticed(t *testing.T) {
	file := func(l *lab) string { return filepath.Join(l.models, "tone", "voice.bin") }
	spoil := map[string]func(path string) error{
		"gone":    os.Remove,
		"damaged": func(path string) error { return os.WriteFile(path, []byte("rubbish"), 0o600) }, // as long as the right one
	}
	for name, spoil := range spoil {
		t.Run(name+" before the click", func(t *testing.T) {
			l := newLab(t)
			if u := l.speak(request("Hello.")); u.State != core.JobDone {
				t.Fatal(u.Error)
			}
			if err := spoil(file(l)); err != nil {
				t.Fatal(err)
			}
			l.changes()
			_, err := l.Generate(request("Hello."))
			wantMessage(t, err, "Download it first")
			if got := l.changes(); !slices.Equal(got, []string{"tone"}) {
				t.Error("changed:", got)
			}
		})
		t.Run(name+" while it waits", func(t *testing.T) {
			l := newLab(t)
			first, err := l.Generate(with(request("Speak forever."), func(r *core.SynthRequest) { r.Model = "echo" }))
			if err != nil {
				t.Fatal(err)
			}
			l.running()
			if _, err := l.Generate(request("Hello.")); err != nil {
				t.Fatal(err)
			}
			if err := spoil(file(l)); err != nil {
				t.Fatal(err)
			}
			l.changes()
			l.Cancel(first)
			l.end()
			if u := l.end(); u.State != core.JobFailed {
				t.Errorf("%+v", u)
			}
			if got := l.changes(); !slices.Contains(got, "tone") {
				t.Error("changed:", got)
			}
		})
	}
}

func TestMemoryAdded(t *testing.T) {
	s := slot{base: 100}
	for use, want := range map[uint64]int64{350: 250, 100: 0, 40: 0} {
		if got := s.added(use); got != want {
			t.Errorf("%d: %d, want %d", use, got, want)
		}
	}
}

// An engine that loads its networks for every section needs the memory again.
func TestMemoryIsCheckedAgain(t *testing.T) {
	l := newLab(t)
	if u := l.speak(request("Hello.")); u.State != core.JobDone {
		t.Fatal(u.Error)
	}
	l.memory = -1 << 30 // far less than the small model of this test needs
	if u := l.speak(request("Loaded.")); u.State != core.JobDone {
		t.Error("a loaded model needs no more memory:", u.Error)
	}
	engineAsleep = true
	defer func() { engineAsleep = false }()
	if u := l.speak(request("Asleep.")); u.State != core.JobFailed || !strings.Contains(u.Error, "memory") {
		t.Errorf("%+v", u)
	}
}
