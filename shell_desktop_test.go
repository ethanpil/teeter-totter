//go:build !server

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAddedExtensionReplacesNoFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.mp3"), []byte("sound"), 0o600); err != nil {
		t.Fatal(err)
	}
	for typed, want := range map[string]string{
		"new":     "new.mp3",
		"new.wav": "new.wav.mp3",
		"new.MP3": "new.MP3",
		"old.mp3": "old.mp3", // the dialog has asked
		"old":     "",
	} {
		got, err := withExtension(filepath.Join(dir, typed), ".mp3")
		if want == "" {
			if err == nil {
				t.Errorf("%s: would replace %s", typed, got)
			}
			continue
		}
		if err != nil || got != filepath.Join(dir, want) {
			t.Errorf("%s: %s %v", typed, got, err)
		}
	}
}
