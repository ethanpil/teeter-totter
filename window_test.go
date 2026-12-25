package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestReachable(t *testing.T) {
	left := &application.Screen{WorkArea: application.Rect{X: -1920, Y: 0, Width: 1920, Height: 1040}}
	main := &application.Screen{WorkArea: application.Rect{X: 0, Y: 0, Width: 1920, Height: 1040}}
	for _, c := range []struct {
		name    string
		screens []*application.Screen
		x, y    int
		want    bool
	}{
		{"inside", []*application.Screen{main}, 100, 100, true},
		{"on the second screen", []*application.Screen{main, left}, -1800, 50, true},
		{"second screen unplugged", []*application.Screen{main}, -1800, 50, false},
		{"title bar above the screen", []*application.Screen{main}, 100, -60, false},
		{"title bar below the screen", []*application.Screen{main}, 100, 1030, false},
		{"screens unknown", nil, 5000, 5000, true},
	} {
		if got := reachable(c.screens, application.Rect{X: c.x, Y: c.y, Width: 1280, Height: 800}); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestLoadPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window.json")
	standard := place{W: 1280, H: 800}
	for content, want := range map[string]place{
		"":  standard,
		"{": standard,
		`{"x":1,"y":2,"w":10,"h":10,"known":true}`:                      standard,
		`{"x":-5,"y":2,"w":1000,"h":700,"known":true,"maximised":true}`: {X: -5, Y: 2, W: 1000, H: 700, Known: true, Maximised: true},
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := loadPlace(path); got != want {
			t.Errorf("%q: %+v", content, got)
		}
	}
	if got := loadPlace(path + ".none"); got != standard {
		t.Errorf("no file: %+v", got)
	}
}
