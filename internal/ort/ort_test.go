package ort

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	onnx "github.com/yalue/onnxruntime_go"

	"github.com/ethanpil/teeter-totter/internal/bundle"
	"github.com/ethanpil/teeter-totter/internal/core"
)

// start loads the library built by scripts/native.sh.
func start(t testing.TB) {
	t.Helper()
	if _, err := bundle.Library(LibraryName()); err != nil {
		t.Skip("run scripts/native.sh first: ", err)
	}
	if err := Init(""); err != nil {
		t.Fatal(err)
	}
}

func open(t testing.TB, name string, o Options) *Session {
	t.Helper()
	start(t)
	s, err := Open(t.Context(), filepath.Join("testdata", name), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func must(t testing.TB) func(Value, error) Value {
	return func(v Value, err error) Value {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { Free(v) })
		return v
	}
}

func TestInit(t *testing.T) {
	err := Init(filepath.Join(t.TempDir(), "gone.so"))
	var ue *core.UserError
	if !errors.As(err, &ue) || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing library: got %v", err)
	}
	start(t)
	if err := Init(""); err != nil {
		t.Error("second Init:", err)
	}
	if !strings.HasPrefix(Version(), "1.28.") {
		t.Error("version", Version())
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := Init(exe); err == nil {
		t.Error("switched to another library")
	}
}

func TestModelInfo(t *testing.T) {
	m, err := readModelInfo("testdata/steps.onnx")
	if err != nil {
		t.Fatal(err)
	}
	in := []IO{{"x", Float32, []int64{1, 1, -1, 2}}, {"past", Float16, []int64{-1, 1, -1, 2}}, {"past_count", Int64, []int64{1}}}
	out := []IO{{"sum", Float32, []int64{}}, {"present", Float16, []int64{-1, 1, -1, 2}}, {"present_count", Int64, []int64{1}}}
	if !reflect.DeepEqual(m.inputs, in) || !reflect.DeepEqual(m.outputs, out) {
		t.Errorf("got %+v\n%+v", m.inputs, m.outputs)
	}
	if want := map[string]string{"language": "en", "note": "Grüße 你好"}; !reflect.DeepEqual(m.metadata, want) {
		t.Errorf("metadata %v", m.metadata)
	}
}

// Damaged files must give an error, not a crash or a huge allocation.
func TestModelInfoDamaged(t *testing.T) {
	good, err := os.ReadFile("testdata/steps.onnx")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "x.onnx")
	read := func(b []byte) error {
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := readModelInfo(path)
		return err
	}
	for name, b := range map[string][]byte{"empty": nil, "cut": good[:len(good)/2], "text": []byte("<!DOCTYPE html><html></html>")} {
		if read(b) == nil {
			t.Error(name, "accepted")
		}
	}
	for i := range good { // any result is fine as long as it returns
		b := slices.Clone(good)
		b[i] ^= 0xFF
		_ = read(b)
	}
}

func TestOpenErrors(t *testing.T) {
	start(t)
	if _, err := Open(t.Context(), "testdata/steps.onnx", Options{Inputs: []string{"x", "nope"}}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Error("unknown input:", err)
	}
	if _, err := Open(t.Context(), "testdata/none.onnx", Options{}); !errors.Is(err, fs.ErrNotExist) {
		t.Error("missing file:", err)
	}
}

// TestCancelledLoad holds up a load in the place where ONNX Runtime would work.
func TestCancelledLoad(t *testing.T) {
	start(t)
	begun, goOn := make(chan struct{}), make(chan struct{})
	slow := Options{Configure: func(*onnx.SessionOptions) error {
		close(begun)
		<-goOn
		return nil
	}}
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-begun
		cancel()
	}()
	if s, err := Open(ctx, "testdata/steps.onnx", slow); !errors.Is(err, context.Canceled) || s != nil {
		t.Fatalf("got %v, %v", s, err)
	}
	short, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	if err := Settled(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("settled while a model was being loaded: %v", err)
	}
	if _, err := Open(short, "testdata/steps.onnx", Options{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("two models were loaded at once: %v", err)
	}
	close(goOn)
	if err := Settled(t.Context()); err != nil {
		t.Error(err)
	}
	open(t, "steps.onnx", Options{})
}

func TestPanicWhileLoading(t *testing.T) {
	start(t)
	broken := Options{Configure: func(*onnx.SessionOptions) error { panic("oh no") }}
	if s, err := Open(t.Context(), "testdata/steps.onnx", broken); s != nil || err == nil || !strings.Contains(err.Error(), "oh no") {
		t.Errorf("got %v, %v", s, err)
	}
	open(t, "steps.onnx", Options{})
}

func TestRunNamed(t *testing.T) {
	s := open(t, "steps.onnx", Options{Threads: 2, Outputs: []string{"present_count", "sum"}})
	v := must(t)
	in := map[string]Value{
		"x":          v(Tensor([]float32{1, 2, 3, 4}, 1, 1, 2, 2)),
		"past":       v(FloatTensor(Float16, []float32{0.5, 0.25}, 1, 1, 1, 2)),
		"past_count": v(Tensor([]int64{1}, 1)),
	}
	r, err := s.RunNamed(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Free()
	if sum, err := r.Floats("sum"); err != nil || !slices.Equal(sum, []float32{10.75}) {
		t.Error("sum", sum, err)
	}
	if n, err := Data[int64](r["present_count"]); err != nil || !slices.Equal(n, []int64{3}) {
		t.Error("count", n, err)
	}
	if _, err := Data[float32](r["present_count"]); err == nil {
		t.Error("read int64 as float32")
	}
	delete(in, "past")
	if _, err := s.RunNamed(t.Context(), in); err == nil || !strings.Contains(err.Error(), "past") {
		t.Error("missing input:", err)
	}
}

func TestRunLeavesOutputsOnError(t *testing.T) {
	s := open(t, "steps.onnx", Options{})
	v := must(t)
	in := []Value{v(Tensor([]float32{1, 2}, 1, 1, 1, 2)), v(Empty(Float16, 1, 1, 0, 2)), v(Tensor([]int64{0}, 1))}
	out := make([]Value, 3)
	if err := s.Run(t.Context(), in, out); err == nil || !strings.Contains(err.Error(), "present") {
		t.Error("half-precision output of unknown size:", err)
	}
	out[1] = v(Empty(Float16, 1, 1, 7, 2)) // wrong size
	if err := s.Run(t.Context(), in, out); err == nil {
		t.Error("wrong output size accepted")
	}
	if out[0] != nil || out[1] == nil || out[2] != nil {
		t.Error("outputs changed:", out)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Run(t.Context(), in, out); err == nil {
		t.Error("ran after Close")
	}
}

func TestCancel(t *testing.T) {
	s := open(t, "count.onnx", Options{})
	v := must(t)
	few, forever := v(Tensor([]int64{1000})), v(Tensor([]int64{math.MaxInt64}))
	run := func(ctx context.Context, n Value) ([]Value, error) {
		out := make([]Value, 1)
		return out, s.Run(ctx, []Value{n}, out)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	began := time.Now()
	out, err := run(ctx, forever)
	if !errors.Is(err, context.DeadlineExceeded) || out[0] != nil {
		t.Errorf("got %v, %v", out, err)
	}
	if d := time.Since(began); d > time.Second {
		t.Errorf("took %v to stop", d)
	}
	out, err = run(t.Context(), few) // the session still works
	if err != nil {
		t.Fatal(err)
	}
	defer Free(out...)
	if got, err := Floats(out[0]); err != nil || got[0] != 1000 {
		t.Error(got, err)
	}
}

func nextState(in string) string {
	if after, ok := strings.CutPrefix(in, "past"); ok {
		return "present" + after
	}
	return ""
}

func TestState(t *testing.T) {
	s := open(t, "steps.onnx", Options{KeepMemory: true})
	newState := func(capacity int) *State {
		st, err := s.NewState(StateOptions{Next: nextState, Axis: 2, Capacity: capacity})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(st.Close)
		return st
	}
	in, out := make([]Value, 3), make([]Value, 3)
	step := func(st *State, x ...float32) float32 {
		t.Helper()
		n := len(x) / 2
		v, err := Tensor(x, 1, 1, int64(n), 2)
		if err != nil {
			t.Fatal(err)
		}
		in[0] = v
		defer Free(v)
		if err := st.Step(t.Context(), in, out, st.Len()+n); err != nil {
			t.Fatal(err)
		}
		sum, err := Floats(out[0])
		if err != nil || out[1] != nil || out[2] != nil {
			t.Fatal(out, err)
		}
		defer Free(out...)
		return sum[0]
	}
	st := newState(2) // small, so that it has to grow
	var want float32
	for i := range 40 {
		x := float32(i)
		want += x + 0.5
		if got := step(st, x, 0.5); got != want {
			t.Fatalf("step %d: %v, want %v", i, got, want)
		}
	}
	if past, err := st.Past("past_count"); err != nil {
		t.Error(err)
	} else if n, err := Data[int64](past); err != nil || n[0] != 40 || st.Len() != 40 {
		t.Error("count", n, err, st.Len())
	}

	fork := newState(1)
	if err := fork.CopyFrom(st); err != nil {
		t.Fatal(err)
	}
	if got := step(fork, 1, 1, 2, 2); got != want+6 {
		t.Error("copied state:", got, want+6)
	}
	if got := step(st, 1, 0); got != want+1 {
		t.Error("original changed by its copy:", got, want+1)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	in[0] = must(t)(Tensor([]float32{9, 9}, 1, 1, 1, 2))
	if err := st.Step(ctx, in, out, st.Len()+1); !errors.Is(err, context.Canceled) {
		t.Error("cancelled step:", err)
	}
	if got := step(st, 1, 0); got != want+2 {
		t.Error("state changed by a cancelled step:", got, want+2)
	}

	if err := st.Reset(); err != nil {
		t.Fatal(err)
	}
	if got := step(st, 3, 4); got != 7 {
		t.Error("after Reset:", got)
	}
	if _, err := s.NewState(StateOptions{Next: func(string) string { return "nope" }}); err == nil {
		t.Error("unknown output accepted")
	}
}

func TestTensorErrors(t *testing.T) {
	start(t)
	for name, f := range map[string]func() (Value, error){
		"too few elements": func() (Value, error) { return Tensor([]float32{1}, 2) },
		"negative size":    func() (Value, error) { return Tensor([]float32{1}, -1) },
		"overflow":         func() (Value, error) { return Empty(Float32, 1<<40, 1<<40) },
		"no element":       func() (Value, error) { return Tensor([]int64{}) },
		"not a float":      func() (Value, error) { return FloatTensor(Int64, []float32{1}, 1) },
	} {
		if v, err := f(); err == nil || v != nil {
			t.Error(name, "accepted", v)
		}
	}
}

func TestFloat16(t *testing.T) {
	// Every half-precision number survives the way there and back.
	for i := range 1 << 16 {
		h := uint16(i)
		f := fromFloat16(h)
		if got := toFloat16(f); got != h && !(f != f && got&0x7FFF == 0x7E00) {
			t.Fatalf("%#04x -> %v -> %#04x", h, f, got)
		}
	}
	for _, c := range []struct {
		in   float32
		want uint16
	}{
		{1, 0x3C00}, {-2, 0xC000}, {65504, 0x7BFF}, {65519.996, 0x7BFF}, {65520, 0x7C00}, {float32(math.Inf(-1)), 0xFC00},
		{1.0 / (1 << 24), 0x0001}, {1.0 / (1 << 25), 0x0000}, {3.0 / (1 << 25), 0x0002}, {0.1, 0x2E66},
		{1 + 1.0/2048, 0x3C00}, {1 + 3.0/2048, 0x3C02}, // halfway: to even
	} {
		if got := toFloat16(c.in); got != c.want {
			t.Errorf("%v: %#04x, want %#04x", c.in, got, c.want)
		}
	}
}

func BenchmarkStep(b *testing.B) {
	s := open(b, "steps.onnx", Options{KeepMemory: true})
	st, err := s.NewState(StateOptions{Next: nextState, Axis: 2, Capacity: 1000})
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()
	in, out := make([]Value, 3), make([]Value, 3)
	in[0] = must(b)(Tensor([]float32{1, 2}, 1, 1, 1, 2))
	b.ReportAllocs()
	for b.Loop() {
		if st.Len() == 1000 {
			if err := st.Reset(); err != nil {
				b.Fatal(err)
			}
		}
		if err := st.Step(b.Context(), in, out, st.Len()+1); err != nil {
			b.Fatal(err)
		}
		Free(out...)
	}
}
