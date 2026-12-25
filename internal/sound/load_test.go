//go:build cgo

package sound

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func save(t *testing.T, name string, b []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad(t *testing.T) {
	mp3, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	picture := append([]byte("ID3\x03\x00\x00\x00\x00\x40\x00"), make([]byte, 64<<7)...) // a tag of 8192 bytes
	for name, b := range map[string][]byte{
		"plain.mp3":          mp3,
		"Grüße.mp3":          append(picture, mp3...),
		"wrong name.wav":     mp3,
		"cut off.mp3":        mp3[:len(mp3)*3/4],
		"trailing junk.mp3":  append(mp3[:len(mp3):len(mp3)], "TAG junk junk"...),
		"damaged middle.mp3": append(append(mp3[:3000:3000], "xxxxxxxxxxxxxx"...), mp3[3014:]...),
	} {
		clip, err := Load(save(t, name, b), time.Minute)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if clip.SampleRate != 22050 || clip.Seconds() < 1.4 || clip.Seconds() > 2.1 {
			t.Errorf("%s: %d Hz, %.3f s", name, clip.SampleRate, clip.Seconds())
		}
		if name == "plain.mp3" {
			if p := purity(clip); p < 0.999 || math.Abs(clip.Seconds()-2) > 0.001 {
				t.Errorf("purity %.4f, %.3f s", p, clip.Seconds())
			}
		}
	}
}

func TestLoadRefuses(t *testing.T) {
	mp3, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	loud := func(n int) []byte { return wavFile(wavPCM, 1, 16, false, []byte(strings.Repeat("ab", n))) }
	for name, tt := range map[string]struct {
		file []byte
		want string // part of the message
	}{
		"long.wav":     {loud(8001), "too long"},
		"long.mp3":     {mp3, "too long"},
		"silent.wav":   {wavFile(wavPCM, 1, 16, false, make([]byte, 100)), "no sound"},
		"empty.wav":    {loud(0), "no sound"},
		"adpcm.wav":    {wavFile(2, 1, 4, false, []byte("ab")), "could not be read"},
		"movie.mp4":    {[]byte("\x00\x00\x00\x20ftypisom and more"), "not a WAV or MP3"},
		"nothing.mp3":  {nil, "not a WAV or MP3"},
		"only tag.mp3": {[]byte("ID3\x03\x00\x00\x7f\x7f\x7f\x7f"), "could not be read"},
		"noise.mp3":    {[]byte("\xff\xfb" + strings.Repeat("\x00", 5000)), "could not be read"},
	} {
		_, err := Load(save(t, name, tt.file), time.Second)
		var user *core.UserError
		if !errors.As(err, &user) || !strings.Contains(user.Message, tt.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Load(filepath.Join(t.TempDir(), "gone.wav"), time.Second); err == nil || !strings.Contains(err.Error(), "no longer be found") {
		t.Error("missing file:", err)
	}
	if _, err := Load(t.TempDir(), time.Second); err == nil {
		t.Error("a folder was accepted")
	}
}

func FuzzDecodeMP3(f *testing.F) {
	mp3, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(mp3[:2000])
	f.Fuzz(func(t *testing.T, b []byte) {
		clip, err := decodeMP3(b, 5)
		if err == nil && clip.Seconds() > 5 {
			t.Error("limit passed")
		}
	})
}
