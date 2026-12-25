package enginekit

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestKeptVoices(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Zoë")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "pocket.bin")
	key := recordingKey("pocket-v1", "abc", []float32{1, 2})
	if err := keep(file, key, []byte("voice")); err != nil {
		t.Fatal(err)
	}
	if got, err := readKept(file, key); err != nil || string(got) != "voice" {
		t.Fatalf("got %q, %v", got, err)
	}
	for name, other := range map[string][]byte{
		"recording": recordingKey("pocket-v1", "abc", []float32{1, 3}),
		"encoder":   recordingKey("pocket-v1", "abd", []float32{1, 2}),
		"version":   recordingKey("pocket-v2", "abc", []float32{1, 2}),
	} {
		if _, err := readKept(file, other); err == nil {
			t.Errorf("another %s: no error", name)
		}
	}
	good, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	flipped := bytes.Clone(good)
	flipped[len(flipped)-1] ^= 1
	for name, bad := range map[string][]byte{"empty": nil, "cut": good[:len(good)-4], "only the key": good[:32], "one bit": flipped} {
		if err := os.WriteFile(file, bad, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := readKept(file, key); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestDeletedVoice has a voice deleted while it is encoded.
func TestDeletedVoice(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "voice")
	err := keep(filepath.Join(folder, "cache", "pocket.bin"), []byte("key"), []byte("voice"))
	if _, back := os.Stat(folder); err == nil || !errors.Is(back, os.ErrNotExist) {
		t.Errorf("the voice came back: %v, %v", err, back)
	}
}
