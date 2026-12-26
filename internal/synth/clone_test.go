package synth

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

// take keeps eight seconds of something with the rhythm of speech.
func (l *lab) take() core.Take {
	l.t.Helper()
	const rate = 16000
	pcm := make([]float32, 9*rate)
	for i := range pcm {
		at := float64(i) / rate
		if at > 0.5 && at < 8.5 {
			pcm[i] = float32(0.2 * math.Abs(math.Sin(math.Pi*at)) * math.Sin(2*math.Pi*200*at))
		}
	}
	t, err := l.voices.AddRecorded(sound.Clip{PCM: pcm, SampleRate: rate}, "en")
	if err != nil || !t.Usable {
		l.t.Fatalf("%+v %v", t, err)
	}
	return t
}

func (l *lab) voice(name string) core.ClonedVoice {
	l.t.Helper()
	v, err := l.voices.Create(core.NewVoice{Take: l.take().ID, Name: name, Language: "en", Agreed: true})
	if err != nil {
		l.t.Fatal(err)
	}
	return v
}

// installEncoder adds the file that only cloned voices need.
func (l *lab) installEncoder() {
	l.t.Helper()
	files, err := l.opt.Catalog.Files(l.t.Context(), "echo")
	if err != nil {
		l.t.Fatal(err)
	}
	voice, err := files("voice.bin")
	if err != nil {
		l.t.Fatal(err)
	}
	put(l.t, filepath.Join(filepath.Dir(voice), "encoder.bin"), []byte("a voice"))
}

func cloneRequest(text, clone string) core.SynthRequest {
	req := request(text)
	req.Model, req.Clone = "echo", clone // Voice is still that of the last preset
	return req
}

func wantMessage(t *testing.T, err error, part string) {
	t.Helper()
	var known *core.UserError
	if !errors.As(err, &known) || !strings.Contains(known.Message, part) {
		t.Errorf("want a message with %q, got %v", part, err)
	}
}

func TestClonedVoice(t *testing.T) {
	l := newLab(t)
	v := l.voice("Grandma Zoë")
	req := cloneRequest("Hello there, this is a voice. And here is some more of it.", v.ID)

	_, err := l.Generate(req)
	wantMessage(t, err, "of Echo is missing")
	l.installEncoder()
	if _, err := l.Check(req); err != nil {
		t.Fatal(err)
	}
	end := l.speak(req)
	if end.State != core.JobDone {
		t.Fatalf("%+v", end)
	}
	clip := *end.Clip
	if clip.VoiceName != "Grandma Zoë" || clip.Request.Clone != v.ID || clip.Request.Voice != "" {
		t.Errorf("%+v", clip)
	}
	if sent := end.Trace.Sections[0].Sent; !strings.HasSuffix(sent, " as "+v.ID) {
		t.Errorf("the engine got no clone: %q", sent)
	}

	if _, err := l.Redo(clip.ID, 1, true); err != nil {
		t.Fatal(err)
	}
	if end := l.end(); end.State != core.JobDone {
		t.Fatalf("%+v", end)
	}

	if err := l.voices.Delete(v.ID); err != nil {
		t.Fatal(err)
	}
	_, err = l.Redo(clip.ID, 1, true)
	wantMessage(t, err, "Grandma Zoë was deleted")
	_, err = l.Generate(req)
	wantMessage(t, err, "voice isn't available")
	if again, err := l.lib.Get(clip.ID); err != nil || again.Missing {
		t.Error("the clip went with the voice:", again, err)
	}
}

// TestEncodingIsNoWork keeps the time for taking in a recording out of the speed.
func TestEncodingIsNoWork(t *testing.T) {
	l := newLab(t)
	l.installEncoder()
	text := strings.Repeat("Hello there, this is a voice. ", 10)
	end := l.speak(cloneRequest(text, l.voice("Ann").ID))
	if end.State != core.JobDone {
		t.Fatalf("%+v", end)
	}
	part, limit := end.Trace.Sections[0], encodingTime.Seconds()
	if part.PrepareSecs != limit || part.SpentSecs > limit/2 || end.Clip.SpentSecs > float64(len(end.Trace.Sections))*limit/2 {
		t.Errorf("the first part took %v and %v to prepare; the clip %v", part.SpentSecs, part.PrepareSecs, end.Clip.SpentSecs)
	}
	spec, err := l.opt.Catalog.Model("echo")
	if err != nil {
		t.Fatal(err)
	}
	if secs, measured := l.opt.Fit.Estimate(spec, core.Choice{Variant: "full", Cloning: true}, 10, false); !measured || secs > 1 {
		t.Errorf("10 seconds of speech are expected to take %v (measured: %v)", secs, measured)
	}
}

// TestNameOfAReadyMadeVoice must tell the two apart in the history.
func TestNameOfAReadyMadeVoice(t *testing.T) {
	l := newLab(t)
	l.installEncoder()
	for name, want := range map[string]string{"ANN": "ANN (my voice)", "Zoë": "Zoë"} {
		if end := l.speak(cloneRequest("Hello.", l.voice(name).ID)); end.State != core.JobDone || end.Clip.VoiceName != want {
			t.Errorf("%s: %+v", name, end)
		}
	}
}

func TestCloneRefused(t *testing.T) {
	l := newLab(t)
	l.installEncoder()
	v := l.voice("Ann")
	req := request("Hello.")
	req.Clone = v.ID
	_, err := l.Generate(req)
	wantMessage(t, err, "Tone can't clone voices. Choose a ready-made voice or another model.")
	_, err = l.Generate(cloneRequest("Hello.", "take:"+l.take().ID))
	wantMessage(t, err, "as a voice first")
	_, err = l.Generate(cloneRequest("Hello.", "../../etc"))
	wantMessage(t, err, "voice isn't available")
}

// TestVoiceDeletedWhileWaiting deletes a voice between the click and its turn.
func TestVoiceDeletedWhileWaiting(t *testing.T) {
	l := newLab(t)
	l.installEncoder()
	v := l.voice("Ann")
	first, err := l.Generate(request("forever"))
	if err != nil {
		t.Fatal(err)
	}
	l.running()
	if _, err := l.Generate(cloneRequest("Hello.", v.ID)); err != nil {
		t.Fatal(err)
	}
	if err := l.voices.Delete(v.ID); err != nil {
		t.Fatal(err)
	}
	l.Cancel(first)
	if end := l.end(); end.State != core.JobCancelled {
		t.Fatalf("%+v", end)
	}
	if end := l.end(); end.State != core.JobFailed || !strings.Contains(end.Error, "voice isn't available") {
		t.Errorf("%+v", end)
	}
}

// TestVoiceDeletedWhileSpeaking must blame the voice, not the file that the
// engine misses.
func TestVoiceDeletedWhileSpeaking(t *testing.T) {
	l := newLab(t)
	l.installEncoder()
	looked := 0
	l.opt.Clone = func(string) (core.Clone, string, error) {
		if looked++; looked > 2 { // after the plan and the start
			return core.Clone{}, "", core.Userf(nil, "This voice isn't available.")
		}
		return core.Clone{ID: "ann", WAV: filepath.Join(t.TempDir(), "gone.wav")}, "Ann", nil
	}
	if end := l.speak(cloneRequest("Hello.", "ann")); end.State != core.JobFailed || !strings.Contains(end.Error, "voice isn't available") {
		t.Errorf("%+v", end)
	}
}

func TestPreview(t *testing.T) {
	l := newLab(t)
	l.installEncoder()
	take := l.take()
	path := filepath.Join(t.TempDir(), "essai ✓.wav")
	for _, clone := range []string{"", "take:" + take.ID, "take:" + take.ID + ":level"} {
		if err := l.Preview(t.Context(), cloneRequest("How do I sound?", clone), path); err != nil {
			t.Fatalf("%q: %v", clone, err)
		}
		if c := l.load(path); c.SampleRate != labRate || c.Seconds() < 0.1 || sound.Peak(c.PCM) < 0.4 {
			t.Errorf("%q: %.2f s", clone, c.Seconds())
		}
	}
	if clips, err := l.lib.List(); err != nil || len(clips) != 0 || len(l.news) != 0 {
		t.Error("the preview left a trace:", clips, l.news, err)
	}

	wantMessage(t, l.Preview(t.Context(), cloneRequest(strings.Repeat("a", maxPreview+1), ""), path), "text is too long")
	wantMessage(t, l.Preview(t.Context(), cloneRequest("silent", ""), path), "no sound")
	wantMessage(t, l.Preview(t.Context(), cloneRequest("broken", ""), path), "Try again or choose another model")
	wantMessage(t, l.Preview(t.Context(), cloneRequest("Hello.", ""), filepath.Join(path, "x.wav")), "Can't write to")
}

func TestPreviewCancelled(t *testing.T) {
	l := newLab(t)
	path := filepath.Join(t.TempDir(), "a.wav")
	cancelled := func(text string) time.Duration {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		began := time.Now()
		if err := l.Preview(ctx, request(text), path); !errors.Is(err, core.ErrCancelled) {
			t.Error("got", err)
		}
		return time.Since(began)
	}
	if d := cancelled("forever"); d > time.Second {
		t.Error("stopped only after", d)
	}
	job, err := l.Generate(request("forever"))
	if err != nil {
		t.Fatal(err)
	}
	l.running()
	if d := cancelled("Hello."); d > time.Second { // still waiting for its turn
		t.Error("left the queue only after", d)
	}
	l.Cancel(job)
	if end := l.end(); end.State != core.JobCancelled {
		t.Errorf("%+v", end)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("a file was left:", err)
	}
}

// TestMeasureForAClone needs no recording: one of the model's voices is used.
func TestMeasureForAClone(t *testing.T) {
	l := newLab(t)
	m, err := l.Measure(t.Context(), "echo", core.Choice{Variant: "full", Language: "en-US", Cloning: true})
	if err != nil || m.RTF <= 0 {
		t.Error(m, err)
	}
}

// TestSilence is for the microphone: the speakers must be free afterwards.
func TestSilence(t *testing.T) {
	l := newLab(t)
	l.Silence() // nothing to stop
	l.player = &fakePlayer{}
	req := request("forever")
	req.Autoplay = true
	job, err := l.Generate(req)
	if err != nil {
		t.Fatal(err)
	}
	l.running()
	l.Silence()
	if !l.player.closed {
		t.Error("the speakers are still in use")
	}
	select {
	case end := <-l.last:
		t.Errorf("the work ended too: %+v", end)
	default:
	}
	l.Cancel(job)
	l.end()
}
