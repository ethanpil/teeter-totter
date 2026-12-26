package synth

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

const threeParts = "The first sentence is about this long. The second sentence is about this long. [pause 1s] The third sentence is about this long."

func near(t *testing.T, what string, got, want, tolerance float64) {
	t.Helper()
	if math.Abs(got-want) > tolerance {
		t.Errorf("%s: got %.4f, want %.4f", what, got, want)
	}
}

// checkSilences compares the clip's own account of its parts with the sound.
func checkSilences(t *testing.T, c *core.Clip, heard sound.Clip) {
	t.Helper()
	near(t, "length", heard.Seconds(), c.Seconds, 0.001)
	at := func(secs float64) int { return min(len(heard.PCM), max(0, int(secs*float64(heard.SampleRate)))) }
	for i, s := range c.Sections {
		end := c.Seconds
		if i+1 < len(c.Sections) {
			end = c.Sections[i+1].Start
		}
		if level := sound.RMS(heard.PCM[at(s.Start+0.1):at(s.Start+s.Seconds-0.2)]); level < 0.3 {
			t.Errorf("section %d: level %.3f where the voice should be", i, level)
		}
		if from, to := at(s.Start+s.Seconds+0.001), at(end-0.001); from < to && sound.Peak(heard.PCM[from:to]) != 0 {
			t.Errorf("section %d: sound in the gap after it", i)
		}
	}
}

func TestGenerate(t *testing.T) {
	l := newLab(t)
	u := l.speak(request(threeParts))
	if u.State != core.JobDone || u.Clip == nil {
		t.Fatalf("%+v", u)
	}
	c := u.Clip
	if len(c.Sections) != 3 || c.Partial || c.VoiceName != "Ann" || c.Request.Settings["steps"] != 8 {
		t.Fatalf("%+v", c)
	}
	for i, s := range c.Sections {
		if !s.CanRedo || s.Seed != int64(7+i) {
			t.Errorf("section %d: %+v", i, s)
		}
		near(t, "section", s.Seconds, float64(len(s.Text))/100+leadIn+tailOut, 0.001)
	}
	gaps := silences(c)
	for i, want := range []float64{0, 0.25, 1, 0} {
		near(t, "gap", gaps[i], want, 0.001)
	}
	checkSilences(t, c, l.load(c.Path))
	if tr := u.Trace; len(tr.Sections) != 3 || tr.Sections[2].Sent == "" || !strings.Contains(tr.Settings, "Steps: Many") {
		t.Errorf("trace: %+v", tr)
	}
	if u.Percent != 100 || u.AudioSecs == 0 {
		t.Errorf("%+v", u)
	}
	if got := l.workFiles(c.ID); len(got) != 4 { // three sections and the description
		t.Error(got)
	}
}

func TestGenerateMP3WithoutKeepingSections(t *testing.T) {
	l := newLab(t)
	l.settings.KeepSections, l.settings.NoGaps, l.settings.KeepSilence = false, true, true
	req := request("The first sentence is about this long. The second sentence is about this long.")
	req.Format, req.Filename = "mp3", "Mein Clip: 1"
	u := l.speak(req)
	c := u.Clip
	if u.State != core.JobDone || c.Name != "Mein Clip 1.mp3" && c.Name != "Mein Clip- 1.mp3" {
		t.Fatalf("%+v %+v", u, c)
	}
	near(t, "length", l.load(c.Path).Seconds(), c.Seconds, 0.01)
	near(t, "second section without gap", c.Sections[1].Start, c.Sections[0].Seconds, 0.001)
	near(t, "silence kept", c.Sections[0].Seconds, 1+float64(len(c.Sections[0].Text))/100, 0.001)
	if c.Sections[0].CanRedo || len(l.workFiles(c.ID)) != 1 {
		t.Error("sections were kept", l.workFiles(c.ID))
	}
	if _, err := l.Redo(c.ID, 0, true); err == nil {
		t.Error("redo without kept sections")
	}
}

func TestCancelKeepsFinishedSections(t *testing.T) {
	l := newLab(t)
	id, err := l.Generate(request("The first sentence is about this long. This one goes on forever and ever."))
	if err != nil {
		t.Fatal(err)
	}
	for l.sectionsDone() == 0 {
		l.running()
	}
	l.Cancel(id)
	u := l.end()
	if u.State != core.JobCancelled || u.Clip == nil || !u.Clip.Partial || len(u.Clip.Sections) != 1 || u.Clip.ID != id {
		t.Fatalf("%+v %+v", u, u.Clip)
	}
	near(t, "length", l.load(u.Clip.Path).Seconds(), u.Clip.Seconds, 0.001)
}

func (l *lab) sectionsDone() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.news[len(l.news)-1].Section
}

func TestCancelWithNothingFinished(t *testing.T) {
	l := newLab(t)
	first, err := l.Generate(request("Speak forever."))
	if err != nil {
		t.Fatal(err)
	}
	second, err := l.Generate(request("A waiting clip."))
	if err != nil {
		t.Fatal(err)
	}
	l.running()
	if !l.Busy() {
		t.Error("not busy")
	}
	if err := l.Unloaded(t.Context(), func(context.Context) error { return nil }); err == nil {
		t.Error("the model was unloaded under a running job")
	}
	l.Cancel(second)
	if u := l.end(); u.ID != second || u.State != core.JobCancelled {
		t.Errorf("waiting job: %+v", u)
	}
	l.Cancel(first)
	if u := l.end(); u.ID != first || u.State != core.JobCancelled || u.Clip != nil {
		t.Errorf("%+v", u)
	}
	if left := l.workFiles(first); left != nil {
		t.Error("left behind:", left)
	}
	clips, err := l.lib.List()
	if err != nil || len(clips) != 0 {
		t.Error(clips, err)
	}
}

func TestFailures(t *testing.T) {
	for _, c := range []struct {
		name, text, message, detail string
		clip                        bool
	}{
		{"error", "It is broken.", "Try again or choose another model", "bad node", false},
		{"error after a good part", "The first sentence is about this long. The second one is broken by a fault.", "another model. Finished parts were saved.", "bad node", true},
		{"panic", "Do not panic.", "Try again or choose another model", "index out of range", false},
		{"no sound", "Be silent.", "no sound", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLab(t)
			u := l.speak(request(c.text))
			if u.State != core.JobFailed || !strings.Contains(u.Error, c.message) || !strings.Contains(u.Trace.ErrorDetail, c.detail) || (u.Clip != nil) != c.clip {
				t.Fatalf("%+v", u)
			}
			if u.Clip == nil && l.workFiles(u.ID) != nil {
				t.Error("left behind:", l.workFiles(u.ID))
			}
			if u := l.speak(request("Now it works again.")); u.State != core.JobDone {
				t.Errorf("next job: %+v", u)
			}
		})
	}
}

func TestRefusedAtOnce(t *testing.T) {
	l := newLab(t)
	for _, c := range []struct {
		message string
		change  func(*core.SynthRequest)
	}{
		{"nothing to read", func(r *core.SynthRequest) { r.Text = " [pause 1s] " }},
		{"model isn't available", func(r *core.SynthRequest) { r.Model = "gone" }},
		{"model size isn't available", func(r *core.SynthRequest) { r.Variant = "tiny" }},
		{"doesn't speak this language", func(r *core.SynthRequest) { r.Language = "fr" }},
		{"voice isn't available", func(r *core.SynthRequest) { r.Voice = "zoe" }},
		{"5 MB of Tone is missing", func(r *core.SynthRequest) { r.Voice = "b" }},
		{"5 MB of Tone is missing", func(r *core.SynthRequest) {
			r.Blend = []core.VoiceMix{{Voice: "a", Weight: 1}, {Voice: "b", Weight: 1}}
		}},
		{"above 0%", func(r *core.SynthRequest) { r.Blend = []core.VoiceMix{{Voice: "a", Weight: math.NaN()}} }},
	} {
		req := request("Hello there.")
		c.change(&req)
		_, err := l.Generate(req)
		var user *core.UserError
		if !errors.As(err, &user) || !strings.Contains(user.Message, c.message) {
			t.Errorf("want %q, got %v", c.message, err)
		}
	}
}

func TestNotEnoughDisk(t *testing.T) {
	l := newLab(t)
	l.free = 50 << 20
	if u := l.speak(request("Hello there.")); u.State != core.JobFailed || !strings.Contains(u.Error, "is free. Free some space") {
		t.Errorf("%+v", u)
	}
	check, err := l.Check(request("Hello there."))
	if err != nil || check.Fits || check.FreeBytes != 50<<20 {
		t.Errorf("%+v %v", check, err)
	}
}

// Set TT_SMALL_DISK to an empty folder on a drive with 1 to 5 MB, for example:
// mount -t tmpfs -o size=2m tmpfs /mnt/small
func TestDiskFillsUp(t *testing.T) {
	dir := os.Getenv("TT_SMALL_DISK")
	if dir == "" {
		t.Skip("TT_SMALL_DISK is not set")
	}
	for _, format := range []string{"wav", "mp3"} {
		for _, keep := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, sections kept: %v", format, keep), func(t *testing.T) { fillDisk(t, dir, format, keep) })
		}
	}
}

func fillDisk(t *testing.T, dir, format string, keep bool) {
	l := newLabIn(t, dir)
	l.settings.KeepSections = keep
	req := request(strings.Repeat("The first sentence is about this long. ", 2000))
	req.Format = format
	u := l.speak(req)
	if u.State != core.JobFailed || !strings.Contains(u.Error, "is full") {
		t.Fatalf("%+v", u)
	}
	if u.Clip == nil {
		t.Fatal("nothing was saved; left behind:", l.workFiles(u.ID))
	}
	near(t, "length", l.load(u.Clip.Path).Seconds(), u.Clip.Seconds, 0.2)
	if u.Clip.Sections[0].CanRedo || len(l.workFiles(u.ID)) > 1 {
		t.Error("sections are still there", l.workFiles(u.ID))
	}
	if err := l.lib.Delete([]string{u.Clip.ID}); err != nil {
		t.Error(err)
	}
}

func TestRedo(t *testing.T) {
	for _, format := range []string{"wav", "mp3"} {
		t.Run(format, func(t *testing.T) {
			l := newLab(t)
			req := request(threeParts)
			req.Format = format
			old := l.speak(req).Clip
			before := l.load(old.Path)

			l.settings.Pronunciations = []core.Pronunciation{{Word: "second", Say: "second and very much longer"}}
			if _, err := l.Redo(old.ID, 1, true); err != nil {
				t.Fatal(err)
			}
			u := l.end()
			c := u.Clip
			if u.State != core.JobDone || c.ID != old.ID || c.Name != old.Name || u.Trace.Unchanged {
				t.Fatalf("%+v", u)
			}
			extra := float64(len(" and very much longer")) / 100
			near(t, "new section", c.Sections[1].Seconds, old.Sections[1].Seconds+extra, 0.001)
			near(t, "third section", c.Sections[2].Start, old.Sections[2].Start+extra, 0.001)
			near(t, "clip", c.Seconds, old.Seconds+extra, 0.001)
			if c.Sections[1].Seed == old.Sections[1].Seed || c.Sections[0] != old.Sections[0] {
				t.Errorf("sections: %+v", c.Sections)
			}
			for i, gap := range silences(old) {
				near(t, "gap", silences(c)[i], gap, 0.001)
			}
			after := l.load(c.Path)
			near(t, "file", after.Seconds()-before.Seconds(), extra, 0.01)
			if format == "wav" {
				checkSilences(t, c, after)
			}
			if got := l.workFiles(c.ID); len(got) != 4 {
				t.Error(got)
			}
			full, err := l.lib.Get(c.ID)
			if err != nil || len(full.Trace.Sections) != 3 || !strings.Contains(full.Trace.Sections[1].Sent, "much longer") {
				t.Errorf("%+v %v", full.Trace, err)
			}
		})
	}
}

// TestIncompletePart has the model get stuck in the second of three parts.
func TestIncompletePart(t *testing.T) {
	l := newLab(t)
	l.speak(request(strings.Repeat("This sentence is here to learn from. ", 10)))
	spec, err := l.opt.Catalog.Model("tone")
	if err != nil {
		t.Fatal(err)
	}
	before := l.opt.Fit.Measured(spec)["full"].RTF
	if before <= 0 {
		t.Fatal("no speed was learned")
	}
	clip := l.speak(request("The first sentence is about this long. The second one is stuck for a while. The third one is about as long.")).Clip
	if len(clip.Sections) != 3 || clip.Sections[0].Incomplete || !clip.Sections[1].Incomplete || clip.Sections[2].Incomplete {
		t.Fatalf("%+v", clip.Sections)
	}
	if after := l.opt.Fit.Measured(spec)["full"].RTF; after > 3*before {
		t.Errorf("being stuck changed the speed from %.4f to %.4f", before, after)
	}
	if _, err := l.Redo(clip.ID, 1, true); err != nil {
		t.Fatal(err)
	}
	if u := l.end(); u.Clip == nil || u.Clip.Sections[1].Incomplete {
		t.Errorf("after another try: %+v", u.Clip)
	}
}

// TestSilentPart leaves out what the model did not say at all.
func TestSilentPart(t *testing.T) {
	u := newLab(t).speak(request("The first sentence is about this long. The second one is a silent one here."))
	if u.Clip == nil || len(u.Clip.Sections) != 2 || u.Clip.Sections[0].Incomplete || !u.Clip.Sections[1].Incomplete {
		t.Errorf("%+v", u.Clip)
	}
}

// TestRedoSpeaksTheSamePart has parts that say something else when they are taken
// for a whole text: one that ends within a sentence, and pieces of one long word.
func TestRedoSpeaksTheSamePart(t *testing.T) {
	l := newLab(t)
	const cut = "This sentence goes on for much longer than the model can take in one go and so it is cut somewhere"
	clip := l.speak(request("Yes. " + cut + ". " + strings.Repeat("abcdefghi", 25) + " and more. Yes. The end is near now.")).Clip
	old, err := l.lib.Get(clip.ID)
	if err != nil || len(old.Sections) < 6 {
		t.Fatalf("%+v %v", old.Sections, err)
	}
	redo := func(section int) (sent string) {
		t.Helper()
		if _, err := l.Redo(clip.ID, section, false); err != nil {
			t.Fatal(err)
		}
		u := l.end()
		if u.State != core.JobDone {
			t.Fatalf("part %d: %+v", section+1, u)
		}
		for _, s := range u.Trace.Sections {
			sent += s.Sent
		}
		return sent
	}
	for i, s := range old.Trace.Sections {
		if got := redo(i); got != s.Sent {
			t.Errorf("part %d: got %q, want %q", i+1, got, s.Sent)
		}
	}
	// A word that became so long that the text is divided in other places.
	l.settings.Pronunciations = []core.Pronunciation{{Word: "sentence", Say: strings.Repeat("sentence ", 12)}}
	if got := redo(1); !strings.Contains(got, "sentence sentence") {
		t.Errorf("without the pronunciation list: %q", got)
	}
}

func TestRedoTellsWhenNothingChanged(t *testing.T) {
	l := newLab(t)
	old := l.speak(request(threeParts)).Clip
	if _, err := l.Redo(old.ID, 1, false); err != nil {
		t.Fatal(err)
	}
	if u := l.end(); u.State != core.JobDone || !u.Trace.Unchanged {
		t.Errorf("%+v %+v", u, u.Trace)
	}
}

func TestRedoOfADeletedClipStopsQuietly(t *testing.T) {
	l := newLab(t)
	old := l.speak(request(threeParts)).Clip
	l.opt.FreeDisk = func(string) (uint64, error) { // asked while the part is made
		return l.free, l.lib.Delete([]string{old.ID})
	}
	if _, err := l.Redo(old.ID, 1, true); err != nil {
		t.Fatal(err)
	}
	if u := l.end(); u.State != core.JobCancelled || !u.Redo || u.Clip != nil {
		t.Errorf("%+v", u)
	}
	if got := l.workFiles(old.ID); got != nil {
		t.Error("left behind:", got)
	}
}

func TestRedoWithADamagedPart(t *testing.T) {
	l := newLab(t)
	old := l.speak(request(threeParts)).Clip
	before := l.load(old.Path)
	put(t, l.lib.SectionFile(old.ID, 2), []byte("RIFF"))
	if _, err := l.Redo(old.ID, 0, true); err != nil {
		t.Fatal(err)
	}
	u := l.end()
	if u.State != core.JobFailed || !strings.Contains(u.Error, "Part 3 is damaged") || !strings.Contains(u.Trace.ErrorDetail, "wav:") {
		t.Errorf("%+v %+v", u, u.Trace)
	}
	if got := l.workFiles(old.ID); len(got) != 4 || l.load(old.Path).Seconds() != before.Seconds() {
		t.Error("the clip was changed", got)
	}
}

func TestTwoRedosInTheQueue(t *testing.T) {
	l := newLab(t)
	old := l.speak(request(threeParts)).Clip
	l.settings.Pronunciations = []core.Pronunciation{{Word: "sentence", Say: "sentence of this text"}}
	for _, section := range []int{0, 2} {
		if _, err := l.Redo(old.ID, section, true); err != nil {
			t.Fatal(err)
		}
	}
	l.end()
	c := l.end().Clip
	extra := float64(len(" of this text")) / 100
	near(t, "first section", c.Sections[0].Seconds, old.Sections[0].Seconds+extra, 0.001)
	near(t, "clip", c.Seconds, old.Seconds+2*extra, 0.001)
	checkSilences(t, c, l.load(c.Path))
}

func TestFailedRedoKeepsTheClip(t *testing.T) {
	l := newLab(t)
	old := l.speak(request(threeParts)).Clip
	before, err := os.ReadFile(old.Path)
	if err != nil {
		t.Fatal(err)
	}
	l.settings.Pronunciations = []core.Pronunciation{{Word: "second", Say: "broken"}}
	if _, err := l.Redo(old.ID, 1, false); err != nil {
		t.Fatal(err)
	}
	if u := l.end(); u.State != core.JobFailed {
		t.Fatalf("%+v", u)
	}
	after, err := os.ReadFile(old.Path)
	if err != nil || !slices.Equal(before, after) {
		t.Error("the clip changed", err)
	}
	if got := l.workFiles(old.ID); len(got) != 4 {
		t.Error(got)
	}
}

func TestMeasure(t *testing.T) {
	l := newLab(t)
	l.speak(request("Hello there."))
	for l.Busy() { // the last news comes a moment before the end
		time.Sleep(time.Millisecond)
	}
	loads := engineLoads
	m, err := l.Measure(t.Context(), "tone", core.Choice{Variant: "full", Language: "en-US", Voice: "a"})
	if err != nil || m.RTF <= 0 || m.FirstSound <= 0 || m.When == 0 {
		t.Fatalf("%+v %v", m, err)
	}
	if engineLoads != loads+1 {
		t.Error("the model was not loaded afresh")
	}
	spec, _ := l.opt.Catalog.Model("tone")
	if got := l.opt.Fit.Measured(spec)["full"]; got.RTF != m.RTF || got.When != m.When {
		t.Errorf("not recorded: %+v", got)
	}
}

func TestThreads(t *testing.T) {
	m := core.Machine{DefaultThreads: 4}
	for _, c := range []struct{ chosen, model, want int }{{0, 0, 4}, {0, 1, 1}, {0, 8, 4}, {3, 1, 3}, {6, 0, 6}} {
		p := &plan{spec: &core.ModelSpec{Threads: c.model}, settings: core.Settings{Threads: c.chosen}}
		if got := threadsFor(p, m); got != c.want {
			t.Errorf("chosen %d, for the model %d: got %d, want %d", c.chosen, c.model, got, c.want)
		}
	}
}

func TestModelStaysLoadedUntilIdle(t *testing.T) {
	l := newLab(t)
	loads, closes := engineLoads, engineCloses
	l.speak(request("Hello there."))
	l.speak(request("Hello again."))
	if id, _ := l.Loaded(); id != "tone" || engineLoads != loads+1 {
		t.Fatal(id, engineLoads-loads)
	}
	for l.Busy() { // for a moment after the last news
		time.Sleep(time.Millisecond)
	}
	l.unloadIdle()
	if err := l.Unloaded(t.Context(), func(context.Context) error { return nil }); err != nil { // waits its turn
		t.Fatal(err)
	}
	if id, bytes := l.Loaded(); id != "" || bytes != 0 || engineCloses != closes+1 {
		t.Error(id, bytes, engineCloses-closes)
	}
}

// The worker may be about to start live sound when the app closes. The sound
// system is taken down right after Close.
func TestNoLiveSoundAfterClose(t *testing.T) {
	l := newLab(t)
	loading := make(chan bool)
	l.slot.prepare = func() error { // called just before live sound starts
		close(loading)
		for !l.closing() {
			time.Sleep(time.Millisecond)
		}
		return nil
	}
	var opened atomic.Bool
	l.opt.OpenPlayer = func(int) (Player, error) {
		opened.Store(true)
		return &fakePlayer{}, nil
	}
	req := request("Hello there.")
	req.Autoplay = true
	if _, err := l.Generate(req); err != nil {
		t.Fatal(err)
	}
	<-loading
	l.Close()
	l.playing().closed()
	if opened.Load() {
		t.Error("the speakers were opened after Close")
	}
}

func (l *lab) closing() bool {
	l.Runner.mu.Lock()
	defer l.Runner.mu.Unlock()
	return l.closed
}

func TestCloseWaitsForReplacedLiveSound(t *testing.T) {
	l := newLab(t)
	old, opened := &slowPlayer{}, make(chan bool, 2)
	l.opt.OpenPlayer = func(int) (Player, error) {
		opened <- true
		return old, nil
	}
	delay := func(float64) float64 { return 1 }
	l.startLive(labRate, delay)
	<-opened
	l.opt.OpenPlayer = func(int) (Player, error) { return &fakePlayer{}, nil }
	l.startLive(labRate, delay)
	l.Close()
	if !old.gone.Load() {
		t.Error("the sound before the last one still has the speakers")
	}
}

// slowPlayer takes a while to free the speakers.
type slowPlayer struct {
	fakePlayer
	gone atomic.Bool
}

func (p *slowPlayer) Close() {
	time.Sleep(100 * time.Millisecond)
	p.gone.Store(true)
}

func TestCloseSavesFinishedSections(t *testing.T) {
	l := newLab(t)
	if _, err := l.Generate(request("The first sentence is about this long. This one goes on forever and ever.")); err != nil {
		t.Fatal(err)
	}
	for l.sectionsDone() == 0 {
		l.running()
	}
	l.Close()
	if u := l.end(); u.State != core.JobCancelled || u.Clip == nil {
		t.Errorf("%+v", u)
	}
	if _, err := l.Generate(request("Too late.")); err == nil {
		t.Error("a closed runner took a job")
	}
}
