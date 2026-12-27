package synth

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/text"
)

func TestTrimmer(t *testing.T) {
	const rate = 1000 // one sample per millisecond
	loud := func(n int) []float32 {
		out := make([]float32, n)
		for i := range out {
			out[i] = 0.5
		}
		return out
	}
	join := func(parts ...[]float32) (all []float32) {
		for _, p := range parts {
			all = append(all, p...)
		}
		return all
	}
	for _, c := range []struct {
		name string
		keep bool
		in   []float32
		want int
	}{
		{"long silence is shortened", false, join(hiss(300), loud(100), hiss(500)), 40 + 100 + 120},
		{"short silence stays", false, join(hiss(10), loud(100), hiss(20)), 130},
		{"pause inside stays", false, join(loud(50), hiss(400), loud(50)), 500},
		{"no silence", false, loud(100), 100},
		{"only silence", false, hiss(400), 0},
		{"switched off", true, join(hiss(300), loud(100), hiss(500)), 900},
		{"switched off, only silence", true, hiss(400), 400},
		{"nothing", false, nil, 0},
	} {
		for _, size := range []int{1, 7, 64, 2000} { // however the sound arrives
			var got []float32
			tr := newTrimmer(rate, c.keep, func(pcm []float32) { got = append(got, pcm...) })
			for in := append([]float32(nil), c.in...); len(in) > 0; {
				n := min(size, len(in))
				tr.write(in[:n])
				in = in[n:]
			}
			tr.finish()
			if len(got) != c.want {
				t.Errorf("%s, pieces of %d: %d samples, want %d", c.name, size, len(got), c.want)
			}
			if len(got) > 0 && (got[0] != 0 || got[len(got)-1] != 0) {
				t.Errorf("%s, pieces of %d: edges %v and %v would click", c.name, size, got[0], got[len(got)-1])
			}
		}
	}
}

func TestStartDelay(t *testing.T) {
	same := func(n int, work, sound float64) []part {
		out := make([]part, n)
		for i := range out {
			out[i] = part{work, sound}
		}
		return out
	}
	for _, c := range []struct {
		name     string
		buffered float64
		rest     []part
		want     float64
	}{
		{"everything is there", 0.1, nil, 0},
		{"fast model, first part ready", 10, same(5, 2, 10), 2*workMargin - 10},
		{"nothing yet", 0, same(3, 1, 10), workMargin},
		{"as fast as speech", 10, same(3, 10, 10), 30*workMargin - 30},
		{"three times slower", 10, same(4, 30, 10), 120*workMargin - 40},
	} {
		if got := startDelay(c.buffered, c.rest); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: got %.2f, want %.2f", c.name, got, c.want)
		}
	}
	if got := startDelay(0.5, streamed(part{5, 20})); got > 0 {
		t.Errorf("a fast streaming model waits %.2f s", got)
	}
}

func TestPaceLearns(t *testing.T) {
	p := pace{}
	if _, known := p.workFor(100); known {
		t.Error("known without any figures")
	}
	p.add(100, 5, 10)
	if secs, _ := p.workFor(200); secs != 10 {
		t.Error(secs)
	}
	p = pace{workGuess: 1, soundGuess: 0.1}
	for range 100 {
		p.add(100, 5, 10)
	}
	if secs, _ := p.workFor(100); math.Abs(secs-5) > 1 {
		t.Error("the guess still counts:", secs)
	}
}

func TestPossible(t *testing.T) {
	slider := core.Control{Type: "range", Min: 1, Max: 3}
	toggle := core.Control{Type: "toggle"}
	choice := core.Control{Type: "select", Options: []core.Option{{Value: 2}, {Value: 4}}}
	for _, c := range []struct {
		control      core.Control
		v, def, want float64
	}{
		{slider, 2.5, 1, 2.5}, {slider, 9, 1, 3}, {slider, -9, 2, 1}, {slider, math.NaN(), 2, 2}, {slider, math.Inf(1), 2, 3},
		{toggle, 1, 0, 1}, {toggle, 0.5, 0, 0},
		{choice, 4, 2, 4}, {choice, 3, 2, 2},
	} {
		if got := possible(&c.control, c.v, c.def); got != c.want {
			t.Errorf("%s %v: got %v, want %v", c.control.Type, c.v, got, c.want)
		}
	}
}

func TestTextOptions(t *testing.T) {
	spec := &core.ModelSpec{Chunk: core.Chunk{Target: 200, Max: 300, Gap: 0.3}}
	for _, c := range []struct {
		name     string
		settings map[string]float64
		max      int
		gap      float64
	}{
		{"none", nil, 300, 0.3},
		{"silence of a sentence", map[string]float64{sentencePause: 0.5}, 300, 0.5},
		{"silence of a section", map[string]float64{sectionPause: 0}, 300, 0},
		{"shorter", map[string]float64{sectionLength: 80}, 80, 0.3},
		{"longer than the model can", map[string]float64{sectionLength: 900}, 300, 0.3},
	} {
		got := textOptions(spec, core.SynthRequest{Settings: c.settings}, core.Settings{}).Spec.Chunk
		if got.Max != c.max || got.Gap != c.gap {
			t.Errorf("%s: got %+v", c.name, got)
		}
	}
	if spec.Chunk.Max != 300 || spec.Chunk.Gap != 0.3 {
		t.Error("the description of the model changed")
	}
}

func TestGapWithinASection(t *testing.T) {
	spec := &core.ModelSpec{Chunk: core.Chunk{Gap: 0.3}}
	for _, c := range []struct {
		settings map[string]float64
		noGaps   bool
		want     float64
	}{
		{nil, false, 0.3}, {map[string]float64{sectionPause: 1}, false, 1}, {map[string]float64{sectionPause: 1}, true, 0}, {nil, true, 0},
	} {
		p := &plan{spec: spec, req: core.SynthRequest{Settings: c.settings}, settings: core.Settings{NoGaps: c.noGaps}}
		if got := p.input(text.Section{}, 1).Gap; got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestVoiceName(t *testing.T) {
	spec := &core.ModelSpec{Voices: []core.Voice{
		{ID: "a", Name: "Ann"},
		{ID: "b", Name: "Bob", Speakers: []core.Speaker{{ID: 3, Name: "young"}, {ID: 5, Name: "old"}}},
	}}
	for _, c := range []struct {
		req  core.SynthRequest
		want string
	}{
		{core.SynthRequest{Voice: "a"}, "Ann"},
		{core.SynthRequest{Voice: "b", Speaker: 5}, "Bob (old)"},
		{core.SynthRequest{Voice: "a", Blend: []core.VoiceMix{{Voice: "a", Weight: 3}, {Voice: "b", Weight: 1}}}, "Ann 75%, Bob 25%"},
	} {
		if got := voiceName(spec, c.req); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
	if got := complete(spec, core.SynthRequest{Voice: "b", Speaker: 9}, core.Settings{}).Speaker; got != 3 {
		t.Error("unknown speaker became", got)
	}
}

func TestVariantThatDesignsVoices(t *testing.T) {
	spec := &core.ModelSpec{
		Capabilities: core.Capabilities{Instructions: true},
		Controls:     []core.Control{{ID: "length", Type: "range", Min: 1, Max: 9, Default: 4}},
		Languages:    []core.Language{{Code: "en", Name: "English"}},
		Voices:       []core.Voice{{ID: "a", Name: "Ann"}},
		Variants:     []core.Variant{{ID: "ready"}, {ID: "design", VoiceDesign: true, Defaults: map[string]float64{"length": 8}}},
	}
	for _, c := range []struct {
		req           core.SynthRequest
		voice, name   string
		length        float64
		refused, tell string
	}{
		{core.SynthRequest{Variant: "ready", Voice: "a"}, "a", "Ann", 4, "", ""},
		{core.SynthRequest{Variant: "ready", Voice: "a", Instruction: "Angry."}, "a", "Ann", 4, "", "Speaking style: Angry."},
		{core.SynthRequest{Variant: "ready"}, "", "", 4, "voice", ""},
		{core.SynthRequest{Variant: "gone", Voice: "a"}, "", "", 4, "This voice type isn't available", ""},
		{core.SynthRequest{Variant: "design", Voice: "a", Instruction: " "}, "", "", 8, "Describe the voice", ""},
		{core.SynthRequest{Variant: "design", Voice: "a", Instruction: "An old man."}, "", "Described voice", 8, "", "Voice description: An old man."},
	} {
		c.req.Language = "en"
		err := checkRequest(spec, c.req)
		if (err != nil) != (c.refused != "") || err != nil && !strings.Contains(err.Error(), c.refused) {
			t.Errorf("%+v: %v", c.req, err)
		}
		if err != nil {
			continue
		}
		req := complete(spec, c.req, core.Settings{})
		if req.Voice != c.voice || req.Settings["length"] != c.length || voiceName(spec, req) != c.name {
			t.Errorf("%+v became %+v, %q", c.req, req, voiceName(spec, req))
		}
		p := &plan{spec: spec, req: req, choice: choiceOf(req)}
		if got := p.describe(); !strings.Contains(got, c.tell) {
			t.Errorf("described as %q", got)
		}
	}
}

// fakePlayer plays as fast as the test wants.
type fakePlayer struct {
	have, at      float64
	playing, lost bool
	finished      bool
	plays, pauses int
	closed        bool
}

func (p *fakePlayer) Append(pcm []float32) { p.have += float64(len(pcm)) / labRate }
func (p *fakePlayer) Finish()              { p.finished = true }
func (p *fakePlayer) Pause() error         { p.playing = false; p.pauses++; return nil }
func (p *fakePlayer) SetVolume(float64)    {}
func (p *fakePlayer) Close()               { p.closed = true }
func (p *fakePlayer) Play() error {
	if p.finished && p.at >= p.have { // as the real one does
		p.at = 0
	}
	p.playing = true
	p.plays++
	return nil
}
func (p *fakePlayer) State() sound.PlayerState {
	secs := func(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
	if p.finished && p.at >= p.have {
		p.playing = false
	}
	return sound.PlayerState{Position: secs(p.at), Duration: secs(p.have), Playing: p.playing, Lost: p.lost, Waiting: p.playing && p.at >= p.have}
}

func TestLive(t *testing.T) {
	need := 5.0 // seconds that must be there before playing starts
	l := &live{rate: labRate, quit: make(chan struct{}), delay: func(buffered float64) float64 { return need - buffered }}
	p := &fakePlayer{}
	step := func(what string, playing bool) {
		t.Helper()
		if more, err := l.step(p); err != nil || !more || p.playing != playing {
			t.Fatalf("%s: playing %v, more %v, %v", what, p.playing, more, err)
		}
	}
	step("nothing there", false)
	l.silence(3)
	step("not enough", false)
	if _, wait := l.status(); math.Abs(wait-2) > 0.01 {
		t.Error("wait", wait)
	}
	l.silence(3)
	step("enough", true)
	p.at = 6
	step("ran dry", false)
	l.silence(1)
	step("a little more", false)
	need = 0.5
	step("enough for the rest", true)
	l.pause(true)
	step("paused by the user", false)
	l.silence(20)
	step("still paused", false)
	l.pause(false)
	step("continued", true)
	need = 100
	step("plays on although the rest got slower", true)
	l.finish()
	step("the end is near", true)
	p.at = p.have
	if more, err := l.step(p); more || err != nil {
		t.Error("the end was not noticed", more, err)
	}
	if p.plays != 3 || p.pauses != 2 {
		t.Error("plays and pauses:", p.plays, p.pauses)
	}
	p.lost = true
	if _, err := l.step(p); err == nil {
		t.Error("lost speakers were not noticed")
	}
}

func TestFinishedClipIsPlayedWhateverTheDelay(t *testing.T) {
	l := &live{rate: labRate, quit: make(chan struct{}), delay: func(float64) float64 { return 100 }}
	p := &fakePlayer{}
	l.silence(1)
	l.finish()
	if _, err := l.step(p); err != nil || !p.playing {
		t.Error("not playing", err)
	}
}

func TestTheEndIsNotHeardTwice(t *testing.T) {
	l := &live{rate: labRate, quit: make(chan struct{}), delay: func(buffered float64) float64 { return 0.5 - buffered }}
	p := &fakePlayer{}
	step := func() bool {
		t.Helper()
		more, err := l.step(p)
		if err != nil {
			t.Fatal(err)
		}
		return more
	}
	l.silence(1)
	step()
	p.at = p.have
	if step(); p.playing {
		t.Fatal("does not wait for more")
	}
	l.finish()
	if more := step(); more || p.plays != 1 || p.at != p.have {
		t.Errorf("played on after the end: more %v, %+v", more, p)
	}
}

func TestNoLiveSound(t *testing.T) {
	var l *live
	l.add(tone(10, 1))
	l.silence(1)
	l.pause(true)
	l.setVolume(1)
	l.finish()
	l.stop()
	l.closed()
	if _, _, on := l.level(); on {
		t.Error("on")
	}
}
