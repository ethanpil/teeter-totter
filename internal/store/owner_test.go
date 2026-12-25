package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOwner(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, _ := open(t, dir)
	mine := s.Owner()
	if again, _ := open(t, dir); again.Owner() != mine {
		t.Error("another owner after a restart")
	}

	copied := filepath.Join(t.TempDir(), "data")
	if err := os.CopyFS(copied, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	if other, _ := open(t, copied); other.Owner() == mine {
		t.Error("a copy of the data folder has the same owner")
	}

	// The same path on another computer, with a data folder of its own.
	if err := os.Remove(filepath.Join(dir, "id.json")); err != nil {
		t.Fatal(err)
	}
	if other, _ := open(t, dir); other.Owner() == mine {
		t.Error("the owner depends only on the path")
	}
	// The same path on another computer, with a synced data folder.
	if ownerName("id", "one", dir) == ownerName("id", "two", dir) {
		t.Error("two computers with the same data folder have the same owner")
	}
}
