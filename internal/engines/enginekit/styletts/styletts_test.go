package styletts

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// table returns a voice whose row n is filled with n+offset.
func table(rows int, offset float32) Voice {
	v := make(Voice, rows*rowSize)
	for i := range v {
		v[i] = float32(i/rowSize) + offset
	}
	return v
}

func TestParseVoice(t *testing.T) {
	want := table(3, 0.5)
	var b []byte
	for _, x := range want {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(x))
	}
	if got, err := ParseVoice(b); err != nil || !slices.Equal(got, want) {
		t.Errorf("got %d numbers, %v", len(got), err)
	}
	broken := slices.Clone(b)
	binary.LittleEndian.PutUint32(broken[40:], math.Float32bits(float32(math.NaN())))
	for name, bad := range map[string][]byte{"empty": nil, "cut short": b[:len(b)-1], "not a number": broken} {
		if _, err := ParseVoice(bad); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestRow(t *testing.T) {
	v := table(3, 0)
	for n, want := range map[int]float32{-1: 0, 0: 0, 2: 2, 3: 2, 900: 2} {
		if got := v.row(n); len(got) != rowSize || got[0] != want || got[rowSize-1] != want {
			t.Errorf("row %d is %v", n, got[0])
		}
	}
}

func TestMix(t *testing.T) {
	a, b := table(2, 0), table(2, 4)
	mix, err := Mix([]Voice{a, b}, []float64{3, 1})
	if err != nil || mix.row(0)[0] != 1 || mix.row(1)[5] != 2 {
		t.Errorf("got %v and %v, %v", mix.row(0)[0], mix.row(1)[5], err)
	}
	if a[0] != 0 || b[0] != 4 {
		t.Error("the voices were changed")
	}
	for name, tt := range map[string]struct {
		voices  []Voice
		weights []float64
	}{
		"nothing":     {nil, nil},
		"counts":      {[]Voice{a, b}, []float64{1}},
		"all zero":    {[]Voice{a, b}, []float64{0, 0}},
		"negative":    {[]Voice{a, b}, []float64{2, -1}},
		"NaN":         {[]Voice{a, b}, []float64{1, math.NaN()}},
		"infinite":    {[]Voice{a, b}, []float64{1, math.Inf(1)}},
		"other sizes": {[]Voice{a, table(3, 0)}, []float64{1, 1}},
	} {
		if _, err := Mix(tt.voices, tt.weights); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestTrim(t *testing.T) {
	quiet, loud := float32(0.001), float32(-0.5)
	for _, tt := range []struct {
		name string
		in   []float32
		pad  int
		want []float32
	}{
		{"both ends", []float32{quiet, quiet, quiet, loud, quiet, loud, quiet, quiet}, 1, []float32{quiet, loud, quiet, loud, quiet}},
		{"pad is longer than the silence", []float32{quiet, loud, quiet}, 5, []float32{quiet, loud, quiet}},
		{"only silence", []float32{quiet, quiet}, 5, nil},
		{"nothing", nil, 5, nil},
	} {
		if got := Trim(tt.in, 0.003, tt.pad); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v", tt.name, got)
		}
	}
}

func TestFade(t *testing.T) {
	for _, n := range []int{0, 1, 7, 8, 100, 5000} {
		pcm := slices.Repeat([]float32{1}, n)
		fade(pcm)
		if n >= 8 && (pcm[0] != 0 || pcm[n-1] != 0) {
			t.Errorf("%d samples: ends are %v and %v", n, pcm[0], pcm[n-1])
		}
		if n > 0 && pcm[n/2] != 1 {
			t.Errorf("%d samples: the middle is %v", n, pcm[n/2])
		}
	}
}

func TestOnlyFile(t *testing.T) {
	spec := &core.ModelSpec{ID: "x", Files: []core.File{
		{Path: "a.onnx", Languages: []string{"fr"}}, {Path: "b.onnx", Languages: []string{"de"}}, {Path: "c.bin"}, {Path: "d.bin"},
	}}
	o := core.LoadOptions{Spec: spec, Choice: core.Choice{Language: "de"}, File: func(p string) (string, error) { return "/m/" + p, nil }}
	if got, err := OnlyFile(o, ".onnx"); got != "/m/b.onnx" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
	for _, extension := range []string{".bin", ".npz"} {
		if _, err := OnlyFile(o, extension); err == nil {
			t.Errorf("%s: no error", extension)
		}
	}
}

func TestUnsupported(t *testing.T) {
	spec := &core.ModelSpec{Languages: []core.Language{{Code: "en-US", Native: "en-us"}, {Code: "ru-RU", Native: "ru"}}}
	for language, want := range map[string]string{"en-US": "д漢", "ru-RU": "漢"} {
		if got := string(Unsupported(spec, language, "Abc д 漢 é.")); got != want {
			t.Errorf("%s: got %q, want %q", language, got, want)
		}
	}
}
