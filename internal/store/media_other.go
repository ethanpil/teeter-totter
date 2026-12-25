//go:build !windows && !darwin

package store

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func mediaFolders() (music, documents string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", ""
	}
	config, err := os.UserConfigDir()
	if err != nil {
		config = filepath.Join(home, ".config")
	}
	// Without the file, or without an entry in it, the usual names apply.
	text, _ := os.ReadFile(filepath.Join(config, "user-dirs.dirs"))
	return xdgFolder(string(text), "MUSIC", filepath.Join(home, "Music"), home),
		xdgFolder(string(text), "DOCUMENTS", filepath.Join(home, "Documents"), home)
}

var xdgLine = regexp.MustCompile(`(?m)^\s*XDG_([A-Z]+)_DIR="(.*)"\s*$`)

func xdgFolder(text, name, fallback, home string) string {
	for _, m := range xdgLine.FindAllStringSubmatch(text, -1) {
		dir := strings.Replace(m[2], "$HOME", home, 1)
		// An entry that points at the home folder itself means "none".
		if m[1] == name && filepath.IsAbs(dir) && filepath.Clean(dir) != filepath.Clean(home) {
			return filepath.Clean(dir)
		}
	}
	return fallback
}
