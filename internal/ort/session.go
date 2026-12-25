package ort

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"slices"
	"sync"

	onnx "github.com/yalue/onnxruntime_go"
)

// Options for Open. The zero value is fine.
type Options struct {
	Threads int // threads for one operation; below 1 means 1

	// Inputs and Outputs choose which ones to use and in what order. Empty means
	// all, in the order of the file. An unknown name is an error.
	Inputs, Outputs []string

	// KeepMemory lets ONNX Runtime hold on to working memory between runs. That
	// is faster for models that take many small steps. It uses more memory when
	// the length of the input varies, so it is off by default.
	KeepMemory bool

	// Configure can change anything else before the model is loaded.
	Configure func(*onnx.SessionOptions) error
}

// Session is one loaded model.
type Session struct {
	Inputs, Outputs []IO // in the order that Run expects
	Metadata        map[string]string

	name string // for error messages
	mu   sync.Mutex
	s    *onnx.DynamicAdvancedSession // nil once closed
}

// loading is occupied while ONNX Runtime loads a model, which it cannot stop. A
// cancelled load goes on in the background, and what it made is thrown away.
var loading = make(chan struct{}, 1)

// Settled waits until no cancelled load is left that takes memory and keeps files
// open. It returns the error of ctx when that comes first.
func Settled(ctx context.Context) error {
	if err := occupy(ctx); err != nil {
		return err
	}
	<-loading
	return nil
}

func occupy(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case loading <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Open loads a model file. Init must have succeeded. When ctx is cancelled it
// returns at once; see Settled for what is left behind.
func Open(ctx context.Context, path string, o Options) (*Session, error) {
	if err := occupy(ctx); err != nil {
		return nil, err
	}
	type result struct {
		s   *Session
		err error
	}
	done := make(chan result)
	go func() {
		defer func() { <-loading }()
		s, err := guarded(path, o)
		select {
		case done <- result{s, err}:
		case <-ctx.Done():
			if err := s.Close(); err != nil {
				slog.Warn("closing a model whose load was cancelled", "file", path, "error", err)
			}
		}
	}()
	select {
	case r := <-done:
		return r.s, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// guarded turns a panic into an error. Nobody else could: a load has a goroutine of
// its own, where a panic would end the app.
func guarded(path string, o Options) (s *Session, err error) {
	defer func() {
		if v := recover(); v != nil {
			s, err = nil, fmt.Errorf("loading %s: internal fault: %v\n%s", filepath.Base(path), v, debug.Stack())
		}
	}()
	return load(path, o)
}

func load(path string, o Options) (*Session, error) {
	info, err := readModelInfo(path)
	if err != nil {
		return nil, err
	}
	s := &Session{name: filepath.Base(path), Metadata: info.metadata}
	if s.Inputs, err = choose(info.inputs, o.Inputs); err != nil {
		return nil, fmt.Errorf("%s: input %w", s.name, err)
	}
	if s.Outputs, err = choose(info.outputs, o.Outputs); err != nil {
		return nil, fmt.Errorf("%s: output %w", s.name, err)
	}
	so, err := sessionOptions(o)
	if err != nil {
		return nil, fmt.Errorf("ort: session options: %w", err)
	}
	defer so.Destroy()
	s.s, err = onnx.NewDynamicAdvancedSession(path, names(s.Inputs), names(s.Outputs), so)
	if err != nil {
		return nil, fmt.Errorf("loading %s: %w", s.name, err)
	}
	return s, nil
}

func sessionOptions(o Options) (*onnx.SessionOptions, error) {
	so, err := onnx.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	err = errors.Join(
		so.SetIntraOpNumThreads(max(1, o.Threads)),
		so.SetInterOpNumThreads(1),
		so.SetExecutionMode(onnx.ExecutionModeSequential),
		// Waiting threads must sleep, not spin: on an old computer spinning takes
		// the processor away from everything else, including sound playback.
		so.AddSessionConfigEntry("session.intra_op.allow_spinning", "0"),
		so.AddSessionConfigEntry("session.inter_op.allow_spinning", "0"),
		so.SetCpuMemArena(o.KeepMemory),
		so.SetMemPattern(o.KeepMemory),
	)
	if err == nil && o.Configure != nil {
		err = o.Configure(so)
	}
	if err != nil {
		return nil, errors.Join(err, so.Destroy())
	}
	return so, nil
}

func choose(all []IO, want []string) ([]IO, error) {
	if len(want) == 0 {
		return all, nil
	}
	out := make([]IO, len(want))
	for i, name := range want {
		k := index(all, name)
		if k < 0 {
			return nil, fmt.Errorf("%q does not exist; the model has %q", name, names(all))
		}
		out[i] = all[k]
	}
	return out, nil
}

func names(list []IO) []string {
	out := make([]string, len(list))
	for i, v := range list {
		out[i] = v.Name
	}
	return out
}

func index(list []IO, name string) int {
	return slices.IndexFunc(list, func(v IO) bool { return v.Name == name })
}

// Input returns the position of an input, or -1.
func (s *Session) Input(name string) int { return index(s.Inputs, name) }

// Output returns the position of an output, or -1.
func (s *Session) Output(name string) int { return index(s.Outputs, name) }

// Run runs the model. in and out follow Inputs and Outputs. A nil entry of out is
// allocated and becomes the caller's to destroy, except that Float16 outputs of
// unknown size must be passed in (see Empty).
//
// When ctx is cancelled the run is stopped and the error of ctx is returned. On
// any error out is as it was before.
func (s *Session) Run(ctx context.Context, in, out []Value) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.s == nil {
		return fmt.Errorf("ort: %s is closed", s.name)
	}
	if len(in) != len(s.Inputs) || len(out) != len(s.Outputs) {
		return fmt.Errorf("ort: %s takes %d inputs and %d outputs, got %d and %d", s.name, len(s.Inputs), len(s.Outputs), len(in), len(out))
	}
	for i, v := range in {
		if v == nil {
			return fmt.Errorf("ort: %s: input %q is not set", s.name, s.Inputs[i].Name)
		}
	}
	before := slices.Clone(out)
	err := s.allocate(out)
	if err == nil {
		err = s.run(ctx, in, out)
	}
	runtime.KeepAlive(in) // ONNX Runtime holds bare pointers into the Go data
	if err != nil {
		restore(out, before)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("running %s: %w", s.name, err)
	}
	return nil
}

// allocate makes the outputs that onnxruntime_go 1.32.1 cannot make itself.
func (s *Session) allocate(out []Value) error {
	for i, spec := range s.Outputs {
		single := spec.Dims != nil && len(spec.Dims) == 0
		if out[i] != nil || (spec.Type != Float16 && !single) {
			continue
		}
		if unknown(spec.Dims) {
			return fmt.Errorf("output %q is half precision: pass a tensor to receive it", spec.Name)
		}
		var err error
		if out[i], err = Empty(spec.Type, spec.Dims...); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) run(ctx context.Context, in, out []Value) error {
	ro, err := onnx.NewRunOptions()
	if err != nil {
		return err
	}
	defer ro.Destroy()
	terminated := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(terminated)
		ro.Terminate() // fails only for destroyed options
	})
	err = s.s.RunWithOptions(in, out, ro)
	if !stop() {
		<-terminated // ro must outlive the call above
	}
	return err
}

// restore frees what a failed run left in out.
func restore(out, before []Value) {
	for i, v := range out {
		// onnxruntime_go can leave a typed nil pointer behind
		if before[i] == nil && v != nil && !reflect.ValueOf(v).IsNil() {
			v.Destroy()
		}
		out[i] = before[i]
	}
}

// Results are outputs by name.
type Results map[string]Value

// Free destroys all results.
func (r Results) Free() {
	for name, v := range r {
		Free(v)
		delete(r, name)
	}
}

// Floats returns the numbers of one output; see the function of the same name.
func (r Results) Floats(name string) ([]float32, error) {
	v, ok := r[name]
	if !ok {
		return nil, fmt.Errorf("ort: no output %q", name)
	}
	return Floats(v)
}

// RunNamed is Run for models that are called once per section, where names read
// better than positions. The caller keeps the inputs and frees the results.
func (s *Session) RunNamed(ctx context.Context, in map[string]Value) (Results, error) {
	values := make([]Value, len(s.Inputs))
	for name, v := range in {
		i := s.Input(name)
		if i < 0 {
			return nil, fmt.Errorf("ort: %s has no input %q; it has %q", s.name, name, names(s.Inputs))
		}
		values[i] = v
	}
	out := make([]Value, len(s.Outputs))
	if err := s.Run(ctx, values, out); err != nil {
		return nil, err
	}
	r := Results{}
	for i, v := range out {
		r[s.Outputs[i].Name] = v
	}
	return r, nil
}

// Require returns an error if the model lacks one of these inputs or outputs.
func (s *Session) Require(inputs, outputs []string) error {
	if _, err := choose(s.Inputs, inputs); err != nil {
		return fmt.Errorf("%s: input %w", s.name, err)
	}
	if _, err := choose(s.Outputs, outputs); err != nil {
		return fmt.Errorf("%s: output %w", s.name, err)
	}
	return nil
}

// Close frees the model. It waits for a run to end, so cancel that first.
// Closing twice is fine, and so is closing one that was never opened (nil).
func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.s == nil {
		return nil
	}
	err := s.s.Destroy()
	s.s = nil
	return err
}
