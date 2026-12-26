package synth

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
)

// slot holds the one loaded model. Only the worker changes it.
type slot struct {
	prepare func() error
	changed func(model string)

	mu     sync.Mutex
	engine core.Engine
	key    engineKey
	base   uint64 // memory of the app before the last model was loaded
}

// engineKey says what an engine was loaded for. A description that was read
// again is another one, so changes in it take effect.
type engineKey struct {
	spec                     *core.ModelSpec
	variant, language, voice string
	threads                  int
}

func keyOf(o core.LoadOptions, t core.EngineType) engineKey {
	k := engineKey{spec: o.Spec, variant: o.Choice.Variant, threads: o.Threads}
	if t.PerLanguage {
		k.language = o.Choice.Language
	}
	if t.PerVoice {
		k.voice = o.Choice.Voice
	}
	return k
}

func (s *slot) model() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.engine == nil {
		return ""
	}
	return s.key.spec.ID
}

// memory is what the app uses beyond what it did before the model was loaded.
func (s *slot) memory() int64 {
	s.mu.Lock()
	loaded, base := s.engine != nil, s.base
	s.mu.Unlock()
	if !loaded {
		return 0
	}
	now, err := sysinfo.RSS()
	if err != nil {
		slog.Warn("memory use unknown", "error", err)
		return 0
	}
	return max(0, int64(now)-int64(base))
}

// added is how much of the app's memory use came with the last loaded model.
func (s *slot) added(use uint64) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return max(0, int64(use)-int64(s.base))
}

func (s *slot) holds(k engineKey) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.engine != nil && s.key == k
}

// asleep reports whether the loaded engine needs all its memory again to speak.
func (s *slot) asleep() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.engine.(core.Sleeper)
	return ok && e.Asleep()
}

// load returns the engine for o and the seconds it took; an engine that is
// already there is used again.
func (s *slot) load(ctx context.Context, o core.LoadOptions, t core.EngineType) (core.Engine, float64, error) {
	key := keyOf(o, t)
	if s.holds(key) {
		return s.engine, 0, nil
	}
	s.unload()
	base, err := sysinfo.RSS()
	if err != nil {
		return nil, 0, err
	}
	began := time.Now()
	var engine core.Engine
	err = guard(func() error {
		if err := s.prepare(); err != nil {
			return err
		}
		engine, err = t.New(ctx, o)
		return err
	})
	if err != nil {
		sysinfo.ReleaseMemory() // whatever a failed attempt left behind
		s.changed(o.Spec.ID)    // perhaps a file is gone
		return nil, 0, err
	}
	s.mu.Lock()
	s.engine, s.key, s.base = engine, key, base
	s.mu.Unlock()
	s.changed(o.Spec.ID)
	return engine, time.Since(began).Seconds(), nil
}

// speak runs the engine on one section. After a panic the engine cannot be
// trusted, so it is dropped.
func (s *slot) speak(ctx context.Context, in core.Input, emit func([]float32) error) (tr core.Trace, err error) {
	err = guard(func() error {
		var err error
		tr, err = s.engine.Speak(ctx, in, emit)
		return err
	})
	if err != nil && ctx.Err() == nil {
		s.changed(s.key.spec.ID) // perhaps a file is gone
	}
	if _, crashed := err.(*panicError); crashed {
		s.unload()
	}
	return tr, err
}

func (s *slot) unload() {
	s.mu.Lock()
	engine, id := s.engine, ""
	if engine != nil {
		id = s.key.spec.ID
	}
	s.engine = nil
	s.mu.Unlock()
	if engine == nil {
		return
	}
	if err := guard(engine.Close); err != nil {
		slog.Error("closing a model", "model", id, "error", err)
	}
	sysinfo.ReleaseMemory() // give it back now: the next model may need it
	s.changed(id)
}

// panicError is a fault in an engine, turned into an ordinary error.
type panicError struct {
	value any
	stack []byte
}

func (e *panicError) Error() string { return fmt.Sprintf("internal fault: %v\n%s", e.value, e.stack) }

func guard(fn func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = &panicError{v, debug.Stack()}
		}
	}()
	return fn()
}
