//go:build !windows && !darwin

package store

import "testing"

func TestXDGFolder(t *testing.T) {
	text := "# comment\nXDG_MUSIC_DIR=\"$HOME/Musik\"\nXDG_DOCUMENTS_DIR=\"$HOME/\"\nXDG_VIDEOS_DIR=\"/data/v\"\n"
	for name, want := range map[string]string{"MUSIC": "/home/a/Musik", "DOCUMENTS": "/fallback", "VIDEOS": "/data/v", "PICTURES": "/fallback"} {
		if got := xdgFolder(text, name, "/fallback", "/home/a"); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}
