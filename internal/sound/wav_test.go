package sound

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func tone(freq float64, rate, n int, amplitude float64) []float32 {
	p := make([]float32, n)
	for i := range p {
		p[i] = float32(amplitude * math.Sin(2*math.Pi*freq*float64(i)/float64(rate)))
	}
	return p
}

func readAll(t *testing.T, b []byte) (*WAVReader, []float32) {
	t.Helper()
	r, err := NewWAVReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var out []float32
	buf := make([]float32, 1000)
	for {
		n, err := r.Read(buf)
		out = append(out, buf[:n]...)
		if err == io.EOF {
			return r, out
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAVRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Grüße 你好.wav")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w, err := NewWAVWriter(f, 24000)
	if err != nil {
		t.Fatal(err)
	}
	pcm := tone(440, 24000, 40000, 0.5)
	if err := w.WriteFloat32(pcm); err != nil {
		t.Fatal(err)
	}

	// A crash now must leave a readable file.
	partial, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if r, got := readAll(t, partial); r.Samples != -1 || len(got) != len(pcm) {
		t.Errorf("unfinished file: Samples %d, read %d", r.Samples, len(got))
	}

	if err := w.WriteInt16([]int16{32767, -32768}); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteFloat32([]float32{7, -7, float32(math.NaN())}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(w.Close(), w.Close()); err != nil {
		t.Fatal(err)
	}
	if w.WriteInt16([]int16{1}) == nil {
		t.Error("wrote after Close")
	}
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if size := binary.LittleEndian.Uint32(whole[4:]); int(size) != len(whole)-8 {
		t.Errorf("RIFF size %d of %d bytes", size, len(whole))
	}
	r, got := readAll(t, whole)
	if r.SampleRate != 24000 || r.Samples != int64(len(pcm)+5) || len(got) != len(pcm)+5 {
		t.Fatalf("%d Hz, %d samples, %d read", r.SampleRate, r.Samples, len(got))
	}
	for i, v := range pcm {
		if math.Abs(float64(got[i]-v)) > 1.0/16384 {
			t.Fatalf("sample %d is %f, want %f", i, got[i], v)
		}
	}
	for i, want := range []float64{1, -1, 1, -1, 0} {
		if v := float64(got[len(pcm)+i]); math.Abs(v-want) > 1e-4 {
			t.Errorf("extreme %d is %f, want %f", i, v, want)
		}
	}
}

// wavFile builds a file with one extra chunk of odd size before the sound.
func wavFile(format uint16, channels, bits int, extensible bool, data []byte) []byte {
	le := binary.LittleEndian
	tag := format
	if extensible {
		tag = wavExtensible
	}
	f := le.AppendUint16(nil, tag)
	f = le.AppendUint16(f, uint16(channels))
	f = le.AppendUint32(f, 8000)
	f = le.AppendUint32(f, uint32(8000*channels*bits/8))
	f = le.AppendUint16(f, uint16(channels*bits/8))
	f = le.AppendUint16(f, uint16(bits))
	if extensible {
		f = le.AppendUint16(f, 22)
		f = append(f, make([]byte, 6)...)
		f = le.AppendUint16(f, format)
		f = append(f, make([]byte, 14)...)
	}
	b := []byte("RIFF\x00\x00\x00\x00WAVELIST\x03\x00\x00\x00abc\x00fmt ")
	b = le.AppendUint32(b, uint32(len(f)))
	b = append(append(b, f...), "data"...)
	b = le.AppendUint32(b, uint32(len(data)))
	return append(b, data...)
}

func TestWAVFormats(t *testing.T) {
	le := binary.LittleEndian
	half32, nan32 := le.AppendUint32(nil, math.Float32bits(0.5)), le.AppendUint32(nil, math.Float32bits(float32(math.NaN())))
	tests := map[string]struct {
		file []byte
		want []float32
	}{
		"8 bit":         {wavFile(wavPCM, 1, 8, false, []byte{192, 128, 0}), []float32{0.5, 0, -1}},
		"16 bit stereo": {wavFile(wavPCM, 2, 16, false, []byte{0, 0x40, 0, 0, 0, 0x80, 0, 0x80}), []float32{0.25, -1}},
		"24 bit":        {wavFile(wavPCM, 1, 24, true, []byte{0, 0, 0x40, 0, 0, 0xC0}), []float32{0.5, -0.5}},
		"32 bit":        {wavFile(wavPCM, 1, 32, false, []byte{0, 0, 0, 0xC0}), []float32{-0.5}},
		"float":         {wavFile(wavFloat, 1, 32, true, append(half32, nan32...)), []float32{0.5, 0}},
		"double":        {wavFile(wavFloat, 1, 64, false, le.AppendUint64(nil, math.Float64bits(-0.25))), []float32{-0.25}},
		"half a frame":  {wavFile(wavPCM, 2, 16, false, []byte{0, 0x40, 0, 0x40, 1}), []float32{0.5}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, got := readAll(t, tt.file)
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestWAVBadFiles(t *testing.T) {
	good := wavFile(wavPCM, 1, 16, false, []byte{1, 2})
	for name, b := range map[string][]byte{
		"empty":        nil,
		"other file":   []byte("RIFF\x00\x00\x00\x00AVI LIST"),
		"cut off":      good[:30],
		"no data":      good[:len(good)-10],
		"12 bit":       wavFile(wavPCM, 1, 12, false, nil),
		"compressed":   wavFile(2, 1, 4, false, nil),
		"no channels":  wavFile(wavPCM, 0, 16, false, nil),
		"data first":   []byte("RIFF\x00\x00\x00\x00WAVEdata\x02\x00\x00\x00ab"),
		"giant format": []byte("RIFF\x00\x00\x00\x00WAVEfmt \xff\xff\xff\xff"),
	} {
		if _, err := NewWAVReader(bytes.NewReader(b)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func FuzzWAVReader(f *testing.F) {
	f.Add(wavFile(wavPCM, 2, 24, true, []byte("123456")))
	f.Fuzz(func(t *testing.T, b []byte) {
		r, err := NewWAVReader(bytes.NewReader(b))
		if err != nil {
			return
		}
		buf := make([]float32, 7)
		for {
			if _, err := r.Read(buf); err != nil {
				return
			}
		}
	})
}

// sink is a file that keeps nothing and fails after some bytes.
type sink struct{ at, limit int64 }

var errFull = errors.New("disk full")

func (s *sink) Write(b []byte) (int, error) {
	n := min(int64(len(b)), s.limit-s.at)
	s.at += n
	if n < int64(len(b)) {
		return int(n), errFull
	}
	return len(b), nil
}

func (s *sink) Seek(off int64, whence int) (int64, error) {
	if whence == io.SeekStart {
		s.at = off
	}
	return s.at, nil
}

func TestWAVLimits(t *testing.T) {
	disk := &sink{limit: 1000}
	w, err := NewWAVWriter(disk, 24000)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.WriteInt16(make([]int16, 100)); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the error stays
		if err := w.WriteInt16(make([]int16, 1000)); !errors.Is(err, errFull) {
			t.Error("full disk:", err)
		}
	}
	if err := w.Close(); err != nil || w.Samples() != 100 || disk.at != wavHeaderSize+200 {
		t.Error("full disk: the part before the failure was not completed:", err, w.Samples(), disk.at)
	}
	if w, err = NewWAVWriter(disk, 24000); err != nil {
		t.Fatal(err)
	}
	disk.limit = 0
	if err := w.Close(); !errors.Is(err, errFull) {
		t.Error("the header could not be completed:", err)
	}

	if w, err = NewWAVWriter(&sink{limit: math.MaxInt64}, 24000); err != nil {
		t.Fatal(err)
	}
	w.samples = (math.MaxUint32-wavHeaderSize)/2 - 10 // as if that much had been written
	if err := w.WriteInt16(make([]int16, 10)); err != nil {
		t.Error("just fits:", err)
	}
	if err := w.WriteInt16(make([]int16, 10)); !errors.Is(err, ErrWAVTooLong) {
		t.Error("4 GB:", err)
	}
}

// A clip is read and written again each time one of its parts is replaced.
func TestSixteenBitsSurviveACopy(t *testing.T) {
	for v := math.MinInt16; v <= math.MaxInt16; v++ {
		b := binary.LittleEndian.AppendUint16(nil, uint16(int16(v)))
		if got := ToInt16(sampleDecoder(wavPCM, 16)(b)); int(got) != v {
			t.Fatalf("%d came back as %d", v, got)
		}
	}
}
