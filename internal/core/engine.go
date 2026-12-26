package core

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Engine runs one loaded model. The app calls it from one goroutine at a time.
type Engine interface {
	// Speak turns one section into sound. emit receives mono samples in -1..1 at
	// SampleRate; the slice may be reused after emit returns. An error from emit
	// or a cancelled ctx must stop the work promptly (terminate the ONNX run)
	// and be returned.
	Speak(ctx context.Context, in Input, emit func(pcm []float32) error) (Trace, error)
	// SampleRate is the rate of the last or next emitted audio for in.Voice.
	SampleRate(voice string) int
	Close() error
}

// Sleeper is an engine that gives its memory back between sections and loads
// its networks again when it speaks. Asleep says whether it has to do that now.
type Sleeper interface {
	Asleep() bool
}

// Input is one section, ready to speak: markup is parsed, text is tidied and
// everything the model cannot do has been removed.
type Input struct {
	Spans       []Span
	Language    string // Language.Code
	Voice       string // Voice.ID; empty when Clone is set or the model designs voices
	Speaker     int
	Blend       []VoiceMix // non-empty replaces Voice
	Clone       *Clone
	Instruction string
	Settings    map[string]float64 // every control of the spec is present
	Seed        int64
	KeepSilence bool // leave the silence before and after the speech
	// Gap is the silence, in seconds, between parts that the engine divides a
	// section into itself, for models that do not speak them in one go.
	Gap float64
}

// Span has exactly one field set.
type Span struct {
	Text string `json:"text,omitempty"`
	IPA  string `json:"ipa,omitempty"`
	Word string `json:"word,omitempty"` // the written word an IPA span replaces (kept with IPA)
	Tag  string `json:"tag,omitempty"`  // already in the model's own form, e.g. "<laugh>"
}

// Text joins spans for models that take plain text.
func (in Input) Text() string {
	var b strings.Builder
	for _, s := range in.Spans {
		switch {
		case s.Tag != "":
			b.WriteString(s.Tag)
		case s.IPA != "":
			b.WriteString(s.Word)
		default:
			b.WriteString(s.Text)
		}
	}
	return b.String()
}

// Setting returns a control's value, or def when it is missing.
func (in Input) Setting(id string, def float64) float64 {
	if v, ok := in.Settings[id]; ok {
		return v
	}
	return def
}

type VoiceMix struct {
	Voice  string  `json:"voice"`
	Weight float64 `json:"weight"`
}

// Clone points at a recording. Engines may keep prepared data in CacheDir,
// under a file name that contains their own name and version. The folder is
// there. When it is gone, the voice was deleted, and it must not be made again.
type Clone struct {
	ID         string
	WAV        string // mono 24 kHz 16-bit
	Transcript string // may be empty
	CacheDir   string
}

// Trace is shown on the Debug tab.
type Trace struct {
	Sent     string   `json:"sent"`     // the exact text or prompt given to the model
	Phonemes string   `json:"phonemes"` // when the model uses them
	Tokens   int      `json:"tokens"`
	Notes    []string `json:"notes"`
	// Incomplete says that words may be missing, for example because the model did
	// not find the end and was stopped. A note tells the details.
	Incomplete bool `json:"incomplete,omitempty"`
	// PrepareSecs went into work that does not depend on the length of the text,
	// such as taking in a recording, or loading networks that take turns. It says
	// nothing about the speed. It is part of the time that Speak took.
	PrepareSecs float64 `json:"prepareSecs,omitempty"`
}

type LoadOptions struct {
	Spec    *ModelSpec
	Choice  Choice
	File    func(path string) (string, error) // spec path -> absolute path of the verified file
	Threads int
	DataDir string // bundled data such as espeak-ng-data
}

// EngineType is what an engine package registers from init.
type EngineType struct {
	New func(ctx context.Context, o LoadOptions) (Engine, error)
	// Unsupported reports characters the model cannot read. It must be cheap and
	// must not need the model to be loaded or installed. Nil means unknown.
	Unsupported func(spec *ModelSpec, c Choice, text string) []rune
	// PerVoice engines keep one file per voice, so changing voice reloads.
	PerVoice bool
	// PerLanguage engines keep one set of files per language.
	PerLanguage bool
}

var (
	enginesMu sync.RWMutex
	engines   = map[string]EngineType{}
)

func RegisterEngine(name string, t EngineType) {
	enginesMu.Lock()
	defer enginesMu.Unlock()
	if _, dup := engines[name]; dup || t.New == nil {
		panic("core: bad engine registration: " + name)
	}
	engines[name] = t
}

func EngineByName(name string) (EngineType, bool) {
	enginesMu.RLock()
	defer enginesMu.RUnlock()
	t, ok := engines[name]
	return t, ok
}

func EngineNames() []string {
	enginesMu.RLock()
	defer enginesMu.RUnlock()
	out := make([]string, 0, len(engines))
	for n := range engines {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// ErrCancelled is what jobs report when the user stopped them.
var ErrCancelled = errors.New("cancelled")

// UserError carries a message written for people. The screen shows Message;
// Cause goes to the Debug tab and the log.
type UserError struct {
	Message string
	Cause   error
}

func (e *UserError) Error() string {
	if e.Cause == nil {
		return e.Message
	}
	return e.Message + ": " + e.Cause.Error()
}
func (e *UserError) Unwrap() error { return e.Cause }

func Userf(cause error, format string, a ...any) error {
	return &UserError{Message: fmt.Sprintf(format, a...), Cause: cause}
}
