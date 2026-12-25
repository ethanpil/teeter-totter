package store

import (
	"os"
	"path/filepath"
)

func mediaFolders() (music, documents string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", ""
	}
	return filepath.Join(home, "Music"), filepath.Join(home, "Documents")
}
