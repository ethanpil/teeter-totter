package pocket

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goodBundle = `{"sample_rate": 24000, "frame_rate": 12.5, "samples_per_frame": 1920, "latent_dim": 32, "conditioning_dim": 1024,
	"flow_type": "lsd", "eos_threshold": -4, "replace_characters": {"’": "'"}, "min_frames_before_eos": 6,
	"flow_lm_state_manifest": [{"input_name": "a", "output_name": "b", "dtype": "bool", "fill": "ones"}]}`

func write(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadBundle(t *testing.T) {
	b, err := readBundle(write(t, "bündel.json", []byte(goodBundle)))
	if err != nil {
		t.Fatal(err)
	}
	if b.Width != 1024 || b.MinSpeechFrames != 6 || b.Replace["’"] != "'" || b.MaxPositions != 1000 || next(b.SpeechState)("a") != "b" {
		t.Errorf("got %+v", b)
	}
	for name, change := range map[string][2]string{
		"not JSON":        {"{", "["},
		"no rate":         {"24000", "0"},
		"rates that lie":  {"12.5", "25"},
		"no width":        {"1024", "0"},
		"another flow":    {`"lsd"`, `"pointwise"`},
		"odd first value": {`"ones"`, `"nan"`},
		"ones in numbers": {`"bool"`, `"int64"`},
	} {
		if _, err := readBundle(write(t, "bundle.json", []byte(strings.Replace(goodBundle, change[0], change[1], 1)))); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := readBundle("missing.json"); err == nil {
		t.Error("missing file: no error")
	}
}

func TestReadVoice(t *testing.T) {
	want := embedding{2, []float32{1, -2, 0.5, 4}}
	good := want.bytes()
	v, err := readVoice(write(t, "Zoë.bin", good), 2)
	if err != nil || v.frames() != 2 || v.data[1] != -2 || v.first(1).frames() != 1 || v.first(9).frames() != 2 {
		t.Fatalf("got %+v, %v", v, err)
	}
	notFinite := embedding{2, []float32{1, float32(math.Inf(1))}}
	uneven := embedding{2, []float32{1, 2, 3}}
	for name, bad := range map[string][]byte{
		"empty": nil, "only the start": good[:8], "cut": good[:len(good)-4], "cut in a number": good[:len(good)-1],
		"infinite": notFinite.bytes(), "uneven": uneven.bytes(),
	} {
		if _, err := readVoice(write(t, "voice.bin", bad), 2); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := readVoice(write(t, "voice.bin", good), 4); err == nil {
		t.Error("voice of another bundle: no error")
	}
}

func TestReadVector(t *testing.T) {
	header := "{'descr': '<f4', 'fortran_order': False, 'shape': (1, 1, 2), }\n"
	file := func(header string, values ...float32) []byte {
		b := append([]byte("\x93NUMPY\x01\x00"), 0, 0)
		binary.LittleEndian.PutUint16(b[8:], uint16(len(header)))
		b = append(b, header...)
		for _, v := range values {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
		}
		return b
	}
	v, err := readVector(write(t, "a.npy", file(header, 3, -4)), 2)
	if err != nil || len(v) != 2 || v[1] != -4 {
		t.Fatalf("got %v, %v", v, err)
	}
	for name, bad := range map[string][]byte{
		"empty": nil, "cut header": file(header)[:20], "too short": file(header, 3), "too long": file(header, 1, 2, 3),
		"other numbers": file(strings.Replace(header, "<f4", ">f4", 1), 3, 4), "not finite": file(header, 1, float32(math.NaN())),
	} {
		if _, err := readVector(write(t, "a.npy", bad), 2); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
