package fit

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func computer(totalGB, freeGB float64) core.Machine {
	return core.Machine{CPU: "Core i5-7200U", Cores: 2, Threads: 4, OS: "windows",
		TotalMemory: int64(totalGB * gb), FreeMemory: int64(freeGB * gb)}
}

// bench is a checker whose computer can be swapped.
type bench struct {
	*Checker
	t    *testing.T
	file string
	m    core.Machine
}

func newBench(t *testing.T, m core.Machine) *bench {
	b := &bench{t: t, file: filepath.Join(t.TempDir(), "speed.json"), m: m}
	b.reopen()
	return b
}

func (b *bench) reopen() {
	b.t.Helper()
	c, err := Open(b.file, func() (core.Machine, error) { return b.m, nil })
	if err != nil {
		b.t.Fatal(err)
	}
	b.Checker = c
}

func model(id string, peakMB int, rtf float64) *core.ModelSpec {
	return &core.ModelSpec{
		ID: id, Name: strings.ToUpper(id), DefaultLanguage: "en-US",
		Languages: []core.Language{{Code: "en-US"}},
		Variants:  []core.Variant{{ID: "full", Label: "Full", PeakMemoryMB: peakMB, RTF: rtf, Recommended: true}},
		Voices:    []core.Voice{{ID: "ann"}, {ID: "heavy", RTF: 4 * rtf, PeakMemoryMB: 2 * peakMB}, {ID: "heavy2", RTF: 4 * rtf, PeakMemoryMB: 2 * peakMB}},
	}
}

func full(voice string) core.Choice { return core.Choice{Variant: "full", Voice: voice} }

func TestLevels(t *testing.T) {
	for _, c := range []struct {
		name    string
		m       core.Machine
		peakMB  int
		rtf     float64
		held    int64
		level   string
		message string
	}{
		{"small model on a 4 GB computer", computer(3.8, 1.5), 350, 0.2, 0, Good, ""},
		{"2 GB model on a 4 GB computer that reports 3.8", computer(3.8, 2.5), 2048, 0.5, 0, Good, ""},
		{"2 GB model when 3.5 is reported", computer(3.5, 3), 2048, 0.5, 0, Blocked, "Needs a computer with about 4 GB of memory. This one has 3.5 GB."},
		{"6 GB model on 8 GB", computer(7.8, 7), 6000, 2.4, 0, Slow, "estimated 2.5 minutes"},
		{"6 GB model on 4 GB, free memory does not matter", computer(3.9, 3.9), 6000, 1, 1 << 40, Blocked, "7.9 GB"},
		{"little free memory", computer(8, 0.5), 1024, 0.5, 0, Busy, "Needs 1 GB of free memory, but only 512 MB is free"},
		{"memory of the loaded model comes back", computer(8, 0.5), 1024, 0.5, 600 * mb, Good, ""},
		{"exactly real time", computer(8, 8), 300, 1, 0, Good, ""},
		{"unknown speed is no warning", computer(8, 8), 300, 0, 0, Good, ""},
	} {
		b := newBench(t, c.m)
		got, err := b.Check(model("m", c.peakMB, c.rtf), "full", "", c.held)
		if err != nil || got.Level != c.level || !strings.Contains(got.Message, c.message) || (c.message == "") != (got.Message == "") {
			t.Errorf("%s: %+v %v", c.name, got, err)
		}
		if got.NeedBytes != int64(c.peakMB)*mb+2*gb || got.Measured {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

func TestMacCountsMemoryItCanFree(t *testing.T) {
	m := computer(8, 0.5)
	m.OS = "darwin"
	if got, _ := newBench(t, m).Check(model("m", 1024, 0.5), "full", "", 0); got.Level != Good {
		t.Errorf("%+v", got)
	}
}

func TestMeasurementsReplacePublishedFigures(t *testing.T) {
	b := newBench(t, computer(8, 6))
	spec := model("m", 500, 0.5)
	if err := b.Record(spec, full("ann"), core.Measurement{RTF: 1.5, PeakMemory: 700 * mb, LoadSecs: 3}); err != nil {
		t.Fatal(err)
	}
	b.reopen()
	got, _ := b.Check(spec, "full", "ann", 0)
	if got.Level != Slow || !got.Measured || got.NeedBytes != 700*mb+2*gb || !strings.Contains(got.Message, "takes about 90 seconds") && !strings.Contains(got.Message, "takes about 1.5 minutes") {
		t.Errorf("%+v", got)
	}
	if m := b.Measured(spec)["full"]; m.RTF != 1.5 || m.When == 0 {
		t.Errorf("%+v", m)
	}
	// A voice with its own figures was not part of that test.
	if heavy, _ := b.Check(spec, "full", "heavy", 0); heavy.Measured || heavy.NeedBytes != 1000*mb+2*gb {
		t.Errorf("%+v", heavy)
	}
}

// A second test in the same run of the app finds memory that is still there from
// the first one, and shows far too little.
func TestMeasuredMemoryIsNeverBelowThePublishedFigure(t *testing.T) {
	b := newBench(t, computer(8, 0.6))
	spec := model("m", 1300, 0.5)
	if err := b.Record(spec, full("ann"), core.Measurement{RTF: 0.4, PeakMemory: 4 * mb}); err != nil {
		t.Fatal(err)
	}
	b.reopen()
	if got, _ := b.Check(spec, "full", "ann", 0); got.Level != Busy || !got.Measured {
		t.Errorf("%+v", got)
	}
	if m := b.Measured(spec)["full"]; m.PeakMemory != 1300*mb || m.RTF != 0.4 {
		t.Errorf("%+v", m)
	}
}

func TestVoicesWithFiguresOfTheirOwnAreMeasuredApart(t *testing.T) {
	b := newBench(t, computer(8, 6))
	spec := model("m", 500, 0.5)
	b.Record(spec, full("heavy"), core.Measurement{RTF: 3, When: 5})
	got := b.Measured(spec)
	if m := got["full/heavy"]; m.RTF != 3 || m.PeakMemory != 1000*mb {
		t.Errorf("result not shown: %+v", got)
	}
	if _, ok := got["full"]; ok {
		t.Errorf("shown for the other voices too: %+v", got)
	}
	if got, _ := b.Check(spec, "full", "ann", 0); got.Level != Good {
		t.Errorf("the heavy voice must not make the others look slow: %+v", got)
	}
}

func TestMeasuredFollowsTheClips(t *testing.T) {
	b := newBench(t, computer(8, 6))
	spec := model("m", 500, 0.5)
	b.Learn(spec, full("ann"), 60, 120)
	if m := b.Measured(spec)["full"]; m.RTF != 2 || m.PeakMemory != 500*mb {
		t.Errorf("%+v", m)
	}
}

func TestNewTestReplacesTheLearnedSpeed(t *testing.T) {
	b := newBench(t, computer(8, 6))
	spec := model("m", 500, 0.5)
	b.Record(spec, full("ann"), core.Measurement{RTF: 1})
	b.Learn(spec, full("ann"), 60, 120) // while the computer was busy
	b.Record(spec, full("ann"), core.Measurement{RTF: 0.5})
	if m := b.Measured(spec)["full"]; m.RTF != 0.5 {
		t.Errorf("shown: %+v", m)
	}
	if secs, _ := b.Estimate(spec, full("ann"), 100, false); secs != 50 {
		t.Errorf("estimate: %v", secs)
	}
}

func TestEstimatesLearn(t *testing.T) {
	b := newBench(t, computer(8, 6))
	spec := model("m", 500, 0.5)
	expect := func(what string, ch core.Choice, load bool, want float64, measured bool) {
		t.Helper()
		if got, m := b.Estimate(spec, ch, 100, load); math.Abs(got-want) > 0.5 || m != measured {
			t.Errorf("%s: %v %v, want %v %v", what, got, m, want, measured)
		}
	}
	expect("published", full("ann"), false, 50, false)
	expect("published, heavy voice", full("heavy"), false, 200, false)
	b.Record(spec, full("ann"), core.Measurement{RTF: 1, LoadSecs: 7})
	expect("tested", full("ann"), false, 100, true)
	expect("tested, not loaded", full("ann"), true, 107, true)
	b.Learn(spec, full("ann"), 1, 30) // too short to count
	expect("after a very short clip", full("ann"), false, 100, true)
	b.Learn(spec, full("ann"), 60, 120)
	expect("after one job", full("ann"), false, 200, true)
	b.reopen()
	expect("after a restart", full("ann"), false, 200, true)
	for range 20 {
		b.Learn(spec, full("ann"), 60, 30)
	}
	expect("follows the recent speed", full("ann"), false, 50, true)
	b.Learn(spec, full("heavy"), 60, 300)
	expect("voices of the same weight share it", full("heavy2"), false, 500, true)
	if secs, _ := b.Estimate(model("m2", 1, 0), full(""), 10, false); secs >= 0 {
		t.Error("unknown speed must be below 0, got", secs)
	}
}

func TestBestVariant(t *testing.T) {
	spec := model("m", 500, 0.5)
	spec.Variants = append(spec.Variants, core.Variant{ID: "small", Label: "Small", PeakMemoryMB: 200, RTF: 0.2}, core.Variant{ID: "mid", PeakMemoryMB: 300, RTF: 0.4})
	heavy := model("m", 500, 0.5)
	heavy.Variants = []core.Variant{{ID: "full", PeakMemoryMB: 9000, RTF: 1, Recommended: true}, {ID: "mid", PeakMemoryMB: 1000, RTF: 0.9}, {ID: "small", PeakMemoryMB: 500, RTF: 0.5}}
	other := model("m", 500, 0.5)
	other.Variants = append(other.Variants, core.Variant{ID: "small", PeakMemoryMB: 200, RTF: 0.2, VoiceDesign: true})
	for _, c := range []struct {
		name     string
		spec     *core.ModelSpec
		measured map[string]float64
		want     string
	}{
		{"published figures do not beat the recommendation", spec, nil, "full"},
		{"one test alone does not either", spec, map[string]float64{"small": 0.1}, "full"},
		{"faster on this computer", spec, map[string]float64{"full": 0.8, "small": 0.4}, "small"},
		{"slightly faster is not enough", spec, map[string]float64{"full": 0.5, "small": 0.45}, "full"},
		{"compressed is slower here", spec, map[string]float64{"full": 0.5, "small": 0.9}, "full"},
		{"faster, but it does something else", other, map[string]float64{"full": 0.8, "small": 0.1}, "full"},
		{"recommended one does not fit", heavy, nil, "small"},
	} {
		b := newBench(t, computer(8, 8))
		for v, rtf := range c.measured {
			b.Record(c.spec, core.Choice{Variant: v}, core.Measurement{RTF: rtf})
		}
		if _, best, err := b.Model(c.spec, nil, 0); best != c.want || err != nil {
			t.Errorf("%s: %q %v", c.name, best, err)
		}
	}
}

func TestProcessor(t *testing.T) {
	spec := model("m", 500, 0.5)
	spec.Variants[0].Needs = []string{"AVX2", "DOTPROD"}
	alone := *spec
	spec.Variants = append(spec.Variants, core.Variant{ID: "plain", Label: "Plain", PeakMemoryMB: 700, RTF: 0.9})
	for _, c := range []struct {
		name     string
		features []string
		spec     *core.ModelSpec
		measured float64
		best     string
		message  string // about "full"
	}{
		{"new processor", []string{"AVX", "AVX2"}, spec, 0, "full", ""},
		{"Apple Silicon", []string{"DOTPROD"}, spec, 0, "full", ""},
		{"old processor", []string{"AVX"}, spec, 0, "plain", `made for newer processors. The version "Plain" is faster here.`},
		{"no other version", []string{"AVX"}, &alone, 0, "full", "made for newer processors."},
		{"the test tells more", []string{"AVX"}, spec, 3, "plain", "one minute of speech takes about 3 minutes"},
		{"faster than expected", []string{"AVX"}, spec, 0.8, "plain", ""},
	} {
		m := computer(8, 8)
		m.Features = c.features
		b := newBench(t, m)
		if c.measured > 0 {
			b.Record(c.spec, full(""), core.Measurement{RTF: c.measured, PeakMemory: gb})
		}
		fits, best, err := b.Model(c.spec, nil, 0)
		got := fits["full"]
		if err != nil || best != c.best || !strings.HasSuffix(strings.TrimSuffix(got.Message, " to make."), c.message) || (c.message == "") != (got.Level == Good) {
			t.Errorf("%s: %q %+v %v", c.name, best, got, err)
		}
		secs, _ := b.Estimate(c.spec, full(""), 10, false)
		if known := secs >= 0; known != (c.message == "" || c.measured > 0) {
			t.Errorf("%s: estimate %v", c.name, secs)
		}
	}
}

func TestSuggestions(t *testing.T) {
	big, small, french := model("big", 6000, 2), model("small", 300, 0.2), model("french", 100, 0.1)
	french.DefaultLanguage, french.Languages = "fr", []core.Language{{Code: "fr"}}
	small.Languages = []core.Language{{Code: "en"}}
	b := newBench(t, computer(3.8, 3))
	fits, _, err := b.Model(big, []*core.ModelSpec{big, french, small}, 0)
	if err != nil || fits["full"].Suggestion != "small" || !strings.Contains(fits["full"].Message, "SMALL fits.") {
		t.Errorf("%+v %v", fits, err)
	}
	if fits, _, _ := b.Model(big, []*core.ModelSpec{big, french}, 0); fits["full"].Suggestion != "french" {
		t.Errorf("%+v", fits)
	}
	if fits, _, _ := b.Model(big, []*core.ModelSpec{big}, 0); fits["full"].Suggestion != "" {
		t.Errorf("%+v", fits)
	}
	big.Variants = append(big.Variants, core.Variant{ID: "lite", Label: "Compressed", PeakMemoryMB: 1000})
	if fits, best, _ := b.Model(big, []*core.ModelSpec{big, small}, 0); fits["full"].Suggestion != "big" || best != "lite" || !strings.Contains(fits["full"].Message, `"Compressed" fits`) {
		t.Errorf("%+v %s", fits, best)
	}
}

func TestChangedHardware(t *testing.T) {
	b := newBench(t, computer(8, 6))
	spec := model("m", 500, 0.5)
	b.Record(spec, full("ann"), core.Measurement{RTF: 2})
	if b.Changed() {
		t.Error("the first start is not a change")
	}
	b.m.TotalMemory -= 200 * mb // the graphics chip took a little more
	b.reopen()
	if b.Changed() || len(b.Measured(spec)) != 1 {
		t.Error("a small difference is the same computer")
	}
	b.m = computer(16, 12)
	b.reopen()
	if !b.Changed() || len(b.Measured(spec)) != 0 {
		t.Error("more memory is a change, and old results do not count")
	}
	b.reopen()
	if b.Changed() {
		t.Error("reported twice")
	}
	b.m = computer(8, 6)
	b.reopen()
	if len(b.Measured(spec)) != 1 {
		t.Error("results of the old hardware should still be there")
	}
	b.m = computer(16, 12)
	if _, err := b.Recheck(); err != nil || b.Changed() {
		t.Error(err)
	}
	b.m = computer(8, 6)
	b.reopen()
	if len(b.Measured(spec)) != 0 {
		t.Error("a re-check must forget other hardware")
	}
}

func TestDamagedFile(t *testing.T) {
	b := newBench(t, computer(8, 6))
	for _, text := range []string{"{", `{"books":[null]}`, `{"books":"x"}`} {
		os.WriteFile(b.file, []byte(text), 0o600)
		b.reopen()
		if err := b.Learn(model("m", 1, 1), full(""), 10, 10); err != nil {
			t.Error(text, err)
		}
	}
}
