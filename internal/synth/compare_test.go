package synth

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/library"
)

// choices puts requests side by side, in places from 1.
func choices(requests ...core.SynthRequest) []core.CompareChoice {
	var out []core.CompareChoice
	for i, r := range requests {
		out = append(out, core.CompareChoice{Place: i + 1, Request: r})
	}
	return out
}

func with(req core.SynthRequest, change func(*core.SynthRequest)) core.SynthRequest {
	change(&req)
	return req
}

func (l *lab) compare(group string, c []core.CompareChoice) string {
	l.t.Helper()
	group, err := l.Compare(group, c)
	if err != nil {
		l.t.Fatal(err)
	}
	return group
}

// ends waits for the last update of n jobs, by place.
func (l *lab) ends(n int) map[int]core.JobUpdate {
	l.t.Helper()
	out := map[int]core.JobUpdate{}
	for range n {
		u := l.end()
		out[u.Place] = u
	}
	return out
}

func TestCompare(t *testing.T) {
	l := newLab(t)
	loads, closes := engineLoads, engineCloses
	ann := request(threeParts)
	echo := with(ann, func(r *core.SynthRequest) { r.Model = "echo" })
	group := l.compare("", choices(
		ann,
		with(ann, func(r *core.SynthRequest) { r.Voice = "b" }), // not downloaded
		echo,
		with(ann, func(r *core.SynthRequest) { r.Settings = map[string]float64{"loud": 1} }),
	))
	ends := l.ends(4)
	if u := ends[2]; u.State != core.JobFailed || u.Group != group || u.Clip != nil || !strings.Contains(u.Error, "Download") {
		t.Errorf("%+v", u)
	}
	for _, place := range []int{1, 3, 4} {
		u := ends[place]
		if u.State != core.JobDone || u.Group != group || u.Clip.Group != group || u.Clip.Place != place {
			t.Errorf("place %d: %+v", place, u)
		}
	}
	if engineLoads != loads+3 || engineCloses != closes+2 {
		t.Errorf("%d models loaded and %d closed", engineLoads-loads, engineCloses-closes)
	}

	// One more for the same comparison, which is found again after a restart.
	l.compare(group, []core.CompareChoice{{Place: 2, Request: echo}})
	l.end()
	clips, err := library.Open(l.lib.Dir()).List()
	if err != nil {
		t.Fatal(err)
	}
	places := []int{}
	for _, c := range clips {
		if c.Group == group {
			places = append(places, c.Place)
		}
	}
	slices.Sort(places)
	if !slices.Equal(places, []int{1, 2, 3, 4}) {
		t.Error(places)
	}
}

func TestCompareGoesOnAfterAFailure(t *testing.T) {
	l := newLab(t)
	l.installEncoder()
	v := l.voice("Zoë")
	req := cloneRequest("Hello there.", v.ID)
	// Holds the queue until the recording is gone.
	first, err := l.Generate(request("Speak forever."))
	if err != nil {
		t.Fatal(err)
	}
	l.running()
	l.compare("", choices(req, request("Hello there.")))
	if err := l.voices.Delete(v.ID); err != nil {
		t.Fatal(err)
	}
	l.Cancel(first)
	l.end()
	ends := l.ends(2)
	if ends[1].State != core.JobFailed || ends[1].Error == "" || ends[2].State != core.JobDone {
		t.Errorf("%+v", ends)
	}
}

func TestCancelComparison(t *testing.T) {
	l := newLab(t)
	req := request("The first sentence is about this long. This one goes on forever and ever.")
	group := l.compare("", choices(req, req, req))
	other, err := l.Generate(request("Not one of them."))
	if err != nil {
		t.Fatal(err)
	}
	for l.sectionsDone() == 0 {
		l.running()
	}
	began := time.Now()
	l.Cancel(group)
	ends := l.ends(3)
	if took := time.Since(began); took > time.Second {
		t.Error("cancelled after", took)
	}
	if u := ends[1]; u.State != core.JobCancelled || u.Clip == nil || !u.Clip.Partial || u.Clip.Place != 1 {
		t.Errorf("%+v", u)
	}
	for _, place := range []int{2, 3} {
		if u := ends[place]; u.State != core.JobCancelled || u.Clip != nil {
			t.Errorf("%+v", u)
		}
	}
	if u := l.end(); u.ID != other || u.State != core.JobDone || u.Group != "" {
		t.Errorf("the clip after the comparison: %+v", u)
	}
}

func TestSkipOneChoice(t *testing.T) {
	l := newLab(t)
	l.compare("", choices(request("Speak forever."), request("Hello there.")))
	l.running()
	l.mu.Lock()
	first := l.news[len(l.news)-1].ID
	l.mu.Unlock()
	l.Cancel(first)
	if ends := l.ends(2); ends[1].State != core.JobCancelled || ends[2].State != core.JobDone {
		t.Errorf("%+v", ends)
	}
}

func TestCompareRefuses(t *testing.T) {
	l := newLab(t)
	req := request("Hello.")
	for name, c := range map[string][]core.CompareChoice{
		"nothing":     nil,
		"place 0":     {{Place: 0, Request: req}},
		"place 5":     {{Place: 5, Request: req}},
		"place twice": {{Place: 1, Request: req}, {Place: 1, Request: req}},
	} {
		if _, err := l.Compare("", c); err == nil {
			t.Error(name)
		}
	}
	if len(l.news) > 0 {
		t.Error(l.news)
	}
}

func TestOutlook(t *testing.T) {
	l := newLab(t)
	v := l.voice("Zoë")
	const tagged = "Hello [laugh] there."
	for _, c := range []struct {
		name    string
		change  func(*core.SynthRequest)
		trouble core.Trouble
		problem string // part of it
	}{
		{"fine", func(*core.SynthRequest) {}, "", ""},
		{"no such model", func(r *core.SynthRequest) { r.Model = "gone" }, core.TroubleModel, "model isn't available"},
		{"no such version", func(r *core.SynthRequest) { r.Variant = "tiny" }, core.TroubleChoice, "model size isn't available"},
		{"no such voice", func(r *core.SynthRequest) { r.Voice = "z" }, core.TroubleChoice, "voice isn't available"},
		{"no such own voice", func(r *core.SynthRequest) { r.Model, r.Clone = "echo", "gone" }, core.TroubleChoice, "voice isn't available"},
		{"cannot copy", func(r *core.SynthRequest) { r.Clone = v.ID }, core.TroubleChoice, "can't clone voices"},
		{"not described", func(r *core.SynthRequest) { r.Model, r.Voice = "design", "" }, core.TroubleDescribe, "Describe the voice"},
		{"described", func(r *core.SynthRequest) { r.Model, r.Voice, r.Instruction = "design", "", "An old man" }, "", ""},
		{"too large", func(r *core.SynthRequest) { r.Model = "huge" }, core.TroubleMemory, "memory"},
		{"not downloaded", func(r *core.SynthRequest) { r.Voice = "b" }, core.TroubleDownload, "Not downloaded"},
		{"no text", func(r *core.SynthRequest) { r.Text = " \n" }, core.TroubleText, "nothing to read"},
		{"no text and not downloaded", func(r *core.SynthRequest) { r.Voice, r.Text = "b", "" }, core.TroubleDownload, "Not downloaded"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := l.Outlook(t.Context(), with(request(tagged), c.change))
			if err != nil || out.Trouble != c.trouble || !strings.Contains(out.Problem, c.problem) || (out.Problem == "") != (c.trouble == "") {
				t.Fatalf("%+v %v", out, err)
			}
			if c.trouble == "" && (len(out.Notes) != 1 || out.Sent != "Hello there." || out.ModelName == "" || out.VoiceName == "" || out.AudioSecs <= 0) {
				t.Errorf("%+v", out)
			}
			if (out.MissingBytes > 0) != (c.trouble == core.TroubleDownload) {
				t.Error("missing", out.MissingBytes)
			}
		})
	}
}

func TestDescribedVoiceMayChange(t *testing.T) {
	l := newLab(t)
	const one, two = "Hello there, my friend.", "Hello there, my friend. [pause 1s] How are you today?"
	described := func(r *core.SynthRequest) { r.Model, r.Voice, r.Instruction = "design", "", "An old man" }
	for _, c := range []struct {
		name string
		req  core.SynthRequest
		want bool
	}{
		{"one part", with(request(one), described), false},
		{"two parts", with(request(two), described), true},
		{"ready-made voice", request(two), false},
	} {
		out, err := l.Outlook(t.Context(), c.req)
		if err != nil || out.Trouble != "" || slices.Contains(out.Notes, "Voice may change between parts") != c.want {
			t.Errorf("%s: %+v %v", c.name, out, err)
		}
		check, err := l.Check(c.req)
		found := slices.ContainsFunc(check.Issues, func(is core.Issue) bool { return is.Message == "Voice may change between parts" })
		if err != nil || found != c.want {
			t.Errorf("%s: %+v %v", c.name, check, err)
		}
	}
}

// TestRescuedClipStaysInItsComparison ends the app without warning.
func TestRescuedClipStaysInItsComparison(t *testing.T) {
	l := newLab(t)
	group := l.compare("", choices(request("The first sentence is about this long. This one goes on forever and ever.")))
	for l.sectionsDone() == 0 {
		l.running()
	}
	copied := filepath.Join(t.TempDir(), "history")
	if err := os.CopyFS(copied, os.DirFS(l.lib.Dir())); err != nil {
		t.Fatal(err)
	}
	after := newLabIn(t, copied)
	after.Rescue()
	clips, err := after.lib.List()
	if err != nil || len(clips) != 1 || clips[0].Group != group || clips[0].Place != 1 {
		t.Errorf("%+v %v", clips, err)
	}
	l.Cancel(group)
}
