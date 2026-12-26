package lame

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/ethanpil/teeter-totter/internal/sound"
)

func tone(rate, secs int) []float32 {
	p := make([]float32, rate*secs)
	for i := range p {
		p[i] = float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
	}
	return p
}

// purity is the share of energy at 440 Hz, without the ends.
func purity(pcm []float32, rate int) float64 {
	const edge = 4000
	pcm = pcm[edge : len(pcm)-edge]
	var energy, s, c float64
	for i, f := range pcm {
		v := float64(f)
		w := 2 * math.Pi * 440 * float64(i) / float64(rate)
		energy += v * v
		s += v * math.Sin(w)
		c += v * math.Cos(w)
	}
	return (s*s + c*c) * 2 / (energy * float64(len(pcm)))
}

func TestFiles(t *testing.T) {
	for _, rate := range []int{8000, 11025, 12000, 16000, 22050, 23456, 24000, 44100, 48000, 96000} {
		for _, kbps := range Bitrates {
			t.Run(fmt.Sprintf("%dHz_%dkbps", rate, kbps), func(t *testing.T) {
				f, err := os.Create(filepath.Join(t.TempDir(), "Grüße.mp3"))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				w, err := NewWriter(f, Options{SampleRate: rate, Bitrate: kbps, Tags: Tags{Title: "你好"}})
				if err != nil {
					t.Fatal(err)
				}
				for p := tone(rate, 2); len(p) > 0; { // odd pieces, as a model delivers them
					n := min(len(p), 7777)
					if err := w.WriteFloat32(p[:n]); err != nil {
						t.Fatal(err)
					}
					p = p[n:]
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				size, err := f.Seek(0, io.SeekCurrent)
				if err != nil {
					t.Fatal(err)
				}
				if want := int64(kbps * 1000 / 8 * 2); size < want || size > want+6000 {
					t.Errorf("%d bytes, want about %d", size, want)
				}
				clip, err := sound.Load(f.Name(), time.Minute)
				if err != nil {
					t.Fatal(err)
				}
				if clip.SampleRate != OutputRate(rate, kbps) {
					t.Errorf("sample rate %d", clip.SampleRate)
				}
				if s := clip.Seconds(); math.Abs(s-2) > 0.001 { // the padding is gone
					t.Errorf("%.4f seconds", s)
				}
				if p := purity(clip.PCM, clip.SampleRate); p < 0.999 {
					t.Errorf("only %.3f of the energy is in the tone", p)
				}
			})
		}
	}
}

func TestStream(t *testing.T) {
	encode := func() []byte {
		var b bytes.Buffer // cannot seek: no Info frame
		w, err := NewWriter(&b, Options{SampleRate: 24000})
		if err != nil {
			t.Fatal(err)
		}
		if err := w.WriteInt16(make([]int16, 24000)); err != nil {
			t.Fatal(err)
		}
		if err := w.WriteFloat32([]float32{float32(math.NaN()), float32(math.Inf(1)), -9}); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Error("second Close:", err)
		}
		if err := w.WriteInt16([]int16{1}); err == nil {
			t.Error("wrote after Close")
		}
		return b.Bytes()
	}
	if !bytes.Equal(encode(), encode()) {
		t.Error("output differs between runs")
	}
}

func TestEmptyClip(t *testing.T) {
	w, err := NewWriter(io.Discard, Options{SampleRate: 24000})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Error(err)
	}
}

func TestBadOptions(t *testing.T) {
	for _, o := range []Options{{SampleRate: 0}, {SampleRate: 96001}, {SampleRate: 24000, Bitrate: 111}} {
		if _, err := NewWriter(io.Discard, o); err == nil {
			t.Errorf("%+v accepted", o)
		}
	}
}

// fullDisk fails after some bytes.
type fullDisk struct{ left int }

var errFull = errors.New("disk full")

func (d *fullDisk) Write(b []byte) (int, error) {
	if d.left -= len(b); d.left < 0 {
		return 0, errFull
	}
	return len(b), nil
}

func TestDiskFull(t *testing.T) {
	if _, err := NewWriter(&fullDisk{}, Options{SampleRate: 24000, Tags: Tags{Title: "x"}}); !errors.Is(err, errFull) {
		t.Error("tag:", err)
	}
	w, err := NewWriter(&fullDisk{left: 1000}, Options{SampleRate: 24000})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.WriteFloat32(tone(24000, 2)); !errors.Is(err, errFull) {
		t.Error("write:", err)
	}
	if err := w.Close(); err != nil {
		t.Error("close reports the failed write again:", err)
	}
	if w, err = NewWriter(&fullDisk{left: 400}, Options{SampleRate: 24000}); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteFloat32(tone(24000, 2)[:100]); err != nil { // stays in the encoder
		t.Fatal(err)
	}
	if err := w.Close(); !errors.Is(err, errFull) {
		t.Error("the end could not be written:", err)
	}
}

func TestTags(t *testing.T) {
	if (Tags{}).id3v23() != nil {
		t.Error("empty tags wrote something")
	}
	b := Tags{Title: "Grüße 你好 🙂", Comment: "voice=af_heart"}.id3v23()
	size := int(b[6])<<21 | int(b[7])<<14 | int(b[8])<<7 | int(b[9])
	if string(b[:5]) != "ID3\x03\x00" || size != len(b)-10 {
		t.Fatalf("header % x for %d bytes", b[:10], len(b))
	}
	text := func(b []byte) string {
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[i*2:])
		}
		return string(utf16.Decode(u))
	}
	got := map[string]string{}
	for b = b[10:]; len(b) > 0; {
		n := int(binary.BigEndian.Uint32(b[4:]))
		skip := 1 + 2 // encoding, byte order mark
		if string(b[:4]) == "COMM" {
			skip += 3 + 4 // language, empty description
		}
		got[string(b[:4])] = text(b[10+skip : 10+n])
		b = b[10+n:]
	}
	if len(got) != 2 || got["TIT2"] != "Grüße 你好 🙂" || got["COMM"] != "voice=af_heart" {
		t.Errorf("%q", got)
	}
}
