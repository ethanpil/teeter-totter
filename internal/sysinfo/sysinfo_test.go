package sysinfo

import (
	"path/filepath"
	"testing"
	"time"
)

func TestMachine(t *testing.T) {
	m, err := Machine()
	if err != nil {
		t.Fatal(err)
	}
	if m.TotalMemory < 1<<30 || m.FreeMemory <= 0 || m.FreeMemory > m.TotalMemory {
		t.Error("memory", m.TotalMemory, m.FreeMemory)
	}
	if m.CPU == "" || m.Cores < 1 || m.Threads < m.Cores || m.DefaultThreads < 1 || m.DefaultThreads > 4 {
		t.Errorf("%+v", m)
	}
	t.Logf("%+v", m)
}

func TestFreeDisk(t *testing.T) {
	dir := t.TempDir()
	have, err := FreeDisk(dir)
	if err != nil || have == 0 {
		t.Fatal(have, err)
	}
	if _, err := FreeDisk(filepath.Join(dir, "not", "there yet", "ünïcode")); err != nil {
		t.Error(err)
	}
}

func TestPeakMeter(t *testing.T) {
	m, err := WatchPeak()
	if err != nil {
		t.Fatal(err)
	}
	block := make([]byte, 64<<20)
	for i := 0; i < len(block); i += 4096 {
		block[i] = 1
	}
	time.Sleep(250 * time.Millisecond)
	peak := m.Stop()
	if grown := peak - m.Start; grown < 60<<20 {
		t.Error("peak missed a 64 MB block: ", grown)
	}
	if again := m.Stop(); block[4096] != 1 || again != peak {
		t.Error("second Stop:", again, peak)
	}
}
