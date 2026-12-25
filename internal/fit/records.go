package fit

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

const (
	// minLearnSecs keeps very short clips from distorting the pace: with them,
	// starting up takes most of the time.
	minLearnSecs = 2
	// learnWindow is the amount of recent sound, in seconds, that the pace
	// mostly depends on. It lets the pace follow a computer that got slower.
	learnWindow = 180
	// sameMemory ignores the small changes in total memory between starts.
	sameMemory = 0.05
)

// hardware identifies a computer as far as speed and memory are concerned.
type hardware struct {
	CPU     string `json:"cpu"`
	Cores   int    `json:"cores"`
	Threads int    `json:"threads"`
	Memory  int64  `json:"memory"`
}

func (h hardware) same(o hardware) bool {
	diff := math.Abs(float64(h.Memory - o.Memory))
	return strings.EqualFold(h.CPU, o.CPU) && h.Cores == o.Cores && h.Threads == o.Threads &&
		diff <= sameMemory*float64(max(h.Memory, o.Memory))
}

// pace is the average speed of finished jobs.
type pace struct {
	RTF       float64 `json:"rtf"`
	AudioSecs float64 `json:"audioSecs"`
}

// book holds what was learned on one computer. Keys come from the key function.
type book struct {
	Hardware hardware                    `json:"hardware"`
	Measured map[string]core.Measurement `json:"measured"`
	Pace     map[string]pace             `json:"pace"`
}

type records struct {
	Last  *hardware `json:"last"` // at the previous start
	Books []*book   `json:"books"`
}

// Checker judges models for one computer. It is safe for concurrent use.
type Checker struct {
	file     string
	read     func() (core.Machine, error)
	features []string // of the processor, which stays the same while the app runs

	mu      sync.Mutex
	rec     records
	book    *book // for the present hardware
	changed bool
}

// Open loads earlier results. read returns the present state of the computer,
// for example sysinfo.Machine.
func Open(file string, read func() (core.Machine, error)) (*Checker, error) {
	m, err := read()
	if err != nil {
		return nil, core.Userf(err, "The memory and processor of this computer could not be read.")
	}
	c := &Checker{file: file, read: read, features: m.Features}
	if err := store.ReadJSON(file, &c.rec); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("earlier speed tests not used", "error", err)
		}
		c.rec = records{}
	}
	now := hardwareOf(m)
	c.changed = c.rec.Last != nil && !c.rec.Last.same(now)
	c.rec.Last = &now // the change is reported once, not at every start
	c.open(now)
	if err := c.save(); err != nil {
		slog.Warn("hardware not remembered", "error", err)
	}
	return c, nil
}

func hardwareOf(m core.Machine) hardware {
	return hardware{CPU: m.CPU, Cores: m.Cores, Threads: m.Threads, Memory: m.TotalMemory}
}

// open turns to the results of the given hardware.
func (c *Checker) open(h hardware) {
	c.rec.Books = slices.DeleteFunc(c.rec.Books, func(b *book) bool { return b == nil })
	i := slices.IndexFunc(c.rec.Books, func(b *book) bool { return b.Hardware.same(h) })
	if i < 0 {
		c.rec.Books = append(c.rec.Books, &book{Hardware: h})
		i = len(c.rec.Books) - 1
	}
	c.book = c.rec.Books[i]
	if c.book.Measured == nil {
		c.book.Measured = map[string]core.Measurement{}
	}
	if c.book.Pace == nil {
		c.book.Pace = map[string]pace{}
	}
}

func (c *Checker) save() error {
	return store.SaveError(store.WriteJSON(c.file, c.rec), "the speed test results", filepath.Dir(c.file))
}

// Machine reads the present state of the computer.
func (c *Checker) Machine() (core.Machine, error) { return c.read() }

// Changed reports whether memory or processor differ from the previous start.
func (c *Checker) Changed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.changed
}

// Recheck reads the hardware again and forgets results from other hardware.
func (c *Checker) Recheck() (core.Machine, error) {
	m, err := c.read()
	if err != nil {
		return m, core.Userf(err, "The memory and processor of this computer could not be read.")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := hardwareOf(m)
	c.rec.Last, c.changed = &now, false
	c.open(now)
	c.rec.Books = []*book{c.book}
	return m, c.save()
}

// key names what is measured. All voices of a variant count as one, except
// those that the description lists with other speed or memory figures.
func key(spec *core.ModelSpec, variant, voice string) string {
	k := spec.ID + "/" + variant
	if v := spec.Voice(voice); v != nil && (v.RTF > 0 || v.PeakMemoryMB > 0) {
		k += fmt.Sprintf("/%g-%d", v.RTF, v.PeakMemoryMB)
	}
	return k
}

// Record stores the result of the built-in speed test. It takes the place of the
// speed learned from earlier clips.
func (c *Checker) Record(spec *core.ModelSpec, ch core.Choice, m core.Measurement) error {
	if m.When == 0 {
		m.When = time.Now().UnixMilli()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	k := key(spec, ch.Variant, ch.Voice)
	c.book.Measured[k] = m
	delete(c.book.Pace, k)
	return c.save()
}

// Measured returns the results of a model on this computer: those of the test,
// with the speed of the clips that were made since. They are listed by variant. A
// voice with figures of its own has results of its own, under variant/voice. The
// memory is never below the published figure, see needed.
func (c *Checker) Measured(spec *core.ModelSpec) map[string]core.Measurement {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]core.Measurement{}
	add := func(name, key string, peakMemoryMB int) {
		m, tested := c.book.Measured[key]
		p, learned := c.book.Pace[key]
		if learned {
			m.RTF = p.RTF
		}
		if tested || learned {
			m.PeakMemory = needed(int64(peakMemoryMB)*mb, m)
			out[name] = m
		}
	}
	for _, v := range spec.Variants {
		base := key(spec, v.ID, "")
		add(v.ID, base, v.PeakMemoryMB)
		for _, voice := range spec.Voices {
			if k := key(spec, v.ID, voice.ID); k != base {
				add(v.ID+"/"+voice.ID, k, cmp.Or(voice.PeakMemoryMB, v.PeakMemoryMB))
			}
		}
	}
	return out
}

// needed returns the memory to count on. The test can only show that a model
// needs more than published, never that it needs less: its text is short, and
// the app reuses memory of its own that an earlier model left behind.
func needed(published int64, m core.Measurement) int64 { return max(published, m.PeakMemory) }

// Learn takes the figures of a finished job: seconds of sound, and seconds of
// work without loading the model.
func (c *Checker) Learn(spec *core.ModelSpec, ch core.Choice, audioSecs, spentSecs float64) error {
	if audioSecs < minLearnSecs || spentSecs <= 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	k := key(spec, ch.Variant, ch.Voice)
	old := c.book.Pace[k]
	total := old.AudioSecs + audioSecs
	c.book.Pace[k] = pace{
		RTF:       (old.RTF*old.AudioSecs + spentSecs) / total,
		AudioSecs: min(total, learnWindow),
	}
	return c.save()
}

// Estimate says how long a text of the given length will take; below 0 means
// unknown. measured is true when the figure comes from this computer. load adds
// the time to load the model, when that is known.
func (c *Checker) Estimate(spec *core.ModelSpec, ch core.Choice, audioSecs float64, load bool) (secs float64, measured bool) {
	f := c.figures(spec, ch.Variant, ch.Voice)
	if f.rtf <= 0 {
		return -1, false
	}
	secs = f.rtf * audioSecs
	if load {
		c.mu.Lock()
		secs += c.book.Measured[key(spec, ch.Variant, ch.Voice)].LoadSecs
		c.mu.Unlock()
	}
	return secs, f.rtfMeasured
}

// figures combines what is known: results from this computer first, then the
// published ones.
func (c *Checker) figures(spec *core.ModelSpec, variant, voice string) figures {
	var f figures
	if v := spec.Variant(variant); v != nil {
		f.peak = int64(v.PeakMemoryMB) * mb
		if v.Suits(c.features) {
			f.rtf = v.RTF
		}
	}
	if v := spec.Voice(voice); v != nil {
		if v.PeakMemoryMB > 0 {
			f.peak = int64(v.PeakMemoryMB) * mb
		}
		if v.RTF > 0 {
			f.rtf = v.RTF
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	k := key(spec, variant, voice)
	if m, ok := c.book.Measured[k]; ok {
		if m.PeakMemory > 0 {
			f.peak, f.peakMeasured = needed(f.peak, m), true
		}
		if m.RTF > 0 {
			f.rtf, f.rtfMeasured = m.RTF, true
		}
	}
	if p, ok := c.book.Pace[k]; ok && p.RTF > 0 {
		f.rtf, f.rtfMeasured = p.RTF, true
	}
	return f
}
