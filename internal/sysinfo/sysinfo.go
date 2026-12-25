// Package sysinfo reports the memory, processor and free disk space of this
// computer.
package sysinfo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/process"
	xcpu "golang.org/x/sys/cpu"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// Memory in bytes. Total is what the system can use, so a "4 GB" computer may
// report 3.8. Available counts what can be used without swapping; on macOS it is
// on the low side, because memory that could be compressed is left out.
type Memory struct{ Total, Available uint64 }

// ReadMemory returns the current memory state.
func ReadMemory() (Memory, error) {
	v, err := mem.VirtualMemory()
	if err != nil {
		return Memory{}, fmt.Errorf("reading memory size: %w", err)
	}
	return Memory{v.Total, v.Available}, nil
}

// CPU describes the processor. Cores is physical, Threads logical.
type CPU struct {
	Model          string
	Cores, Threads int
	Features       []string // of AVX, AVX2, AVX512, VNNI, DOTPROD
}

// ReadCPU returns the processor; a name that cannot be read stays empty.
func ReadCPU() CPU {
	c := CPU{
		Model:    strings.Join(strings.Fields(cpuModel()), " "),
		Threads:  runtime.NumCPU(),
		Features: features(),
	}
	if n, err := cpu.Counts(false); err == nil {
		c.Cores = n
	}
	if c.Cores < 1 || c.Cores > c.Threads {
		c.Cores = c.Threads
	}
	return c
}

// features lists what matters to the speed of a model. Without VNNI or DOTPROD,
// compressed (int8) models are often no faster than full ones.
func features() []string {
	list := []string{}
	for _, f := range []struct {
		name string
		has  bool
	}{
		{"AVX", xcpu.X86.HasAVX},
		{"AVX2", xcpu.X86.HasAVX2},
		{"AVX512", xcpu.X86.HasAVX512F},
		{"VNNI", xcpu.X86.HasAVX512VNNI || xcpu.X86.HasAVXVNNI},
		// every Apple Silicon Mac has it
		{"DOTPROD", runtime.GOARCH == "arm64" && (runtime.GOOS == "darwin" || xcpu.ARM64.HasASIMDDP)},
	} {
		if f.has {
			list = append(list, f.name)
		}
	}
	return list
}

// Machine collects everything the screen shows about this computer.
func Machine() (core.Machine, error) {
	m, err := ReadMemory()
	if err != nil {
		return core.Machine{}, err
	}
	c := ReadCPU()
	return core.Machine{
		CPU:            c.Model,
		Cores:          c.Cores,
		Threads:        c.Threads,
		Features:       c.Features,
		TotalMemory:    int64(m.Total),
		FreeMemory:     int64(m.Available),
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		DefaultThreads: DefaultThreads(c.Cores),
	}, nil
}

// DefaultThreads is how many threads a model gets unless the user chooses: the
// physical cores, but at most 4, so that other programs stay usable.
func DefaultThreads(cores int) int { return max(1, min(4, cores)) }

// FreeDisk returns the bytes this user may write under path, which need not
// exist yet: the nearest existing parent decides.
func FreeDisk(path string) (uint64, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return 0, err
	}
	u, err := disk.Usage(existingParent(path))
	if err != nil {
		return 0, fmt.Errorf("reading free space for %s: %w", path, err)
	}
	return u.Free, nil
}

func existingParent(path string) string {
	for {
		_, err := os.Stat(path)
		up := filepath.Dir(path)
		if !errors.Is(err, fs.ErrNotExist) || up == path {
			return path
		}
		path = up
	}
}

// RSS returns the memory this process uses in bytes, native code included.
func RSS() (uint64, error) {
	p, err := process.NewProcess(int32(os.Getpid()))
	if err != nil {
		return 0, fmt.Errorf("reading memory use: %w", err)
	}
	m, err := p.MemoryInfo()
	if err != nil {
		return 0, fmt.Errorf("reading memory use: %w", err)
	}
	return m.RSS, nil
}

// PeakMeter samples RSS in the background to find the highest value.
type PeakMeter struct {
	Start uint64 // memory use when the meter was started

	peak uint64
	quit chan struct{}
	done chan struct{}
	once sync.Once
}

// WatchPeak starts measuring. Call Stop to end it.
func WatchPeak() (*PeakMeter, error) {
	now, err := RSS()
	if err != nil {
		return nil, err
	}
	m := &PeakMeter{Start: now, peak: now, quit: make(chan struct{}), done: make(chan struct{})}
	go m.watch()
	return m, nil
}

func (m *PeakMeter) watch() {
	defer close(m.done)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		// It worked a moment ago; a missed sample only makes the peak less exact.
		if now, err := RSS(); err == nil {
			m.peak = max(m.peak, now)
		}
		select {
		case <-tick.C:
		case <-m.quit:
			return
		}
	}
}

// Stop ends the measurement and returns the highest memory use seen, in bytes.
// Calling it again returns the same value.
func (m *PeakMeter) Stop() uint64 {
	m.once.Do(func() { close(m.quit) })
	<-m.done
	return m.peak
}
