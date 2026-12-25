package app

import (
	"context"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/voices"
)

// talk is something with the rhythm and the uneven waves of speech.
func talk(seconds, rate int) []float32 {
	random := rand.New(rand.NewPCG(1, 2))
	out, loud := make([]float32, seconds*rate), 0.0
	for i := range out {
		if i%(rate/100) == 0 {
			loud = 0.1 + 0.4*math.Pow(random.Float64(), 3)
		}
		at := float64(i) / float64(rate)
		out[i] = float32(loud * math.Abs(math.Sin(2*math.Pi*at)) * math.Sin(2*math.Pi*200*at))
	}
	return out
}

func saveWAV(t *testing.T, path string, c sound.Clip) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w, err := sound.NewWAVWriter(f, c.SampleRate)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.WriteFloat32(c.PCM); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func fetch(a *App, url string) (int, string) {
	w := httptest.NewRecorder()
	a.Media(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest("GET", url, nil))
	return w.Code, w.Body.String()
}

// TestVoices goes from a file to a voice and back, as the screen does.
func TestVoices(t *testing.T) {
	a, shell := newTestApp(t)
	if take, err := a.Voices.OpenRecording(); take != nil || err != nil {
		t.Error("closed dialog:", take, err)
	}
	shell.answer = filepath.Join(t.TempDir(), "Tante Käthe.wav")
	saveWAV(t, shell.answer, sound.Clip{PCM: slices.Concat(make([]float32, 16000), talk(12, 16000), make([]float32, 16000)), SampleRate: 16000})
	take, err := a.Voices.OpenRecording()
	if err != nil || !take.Usable || take.Source != "Tante Käthe.wav" || !strings.HasSuffix(take.URL, ".wav") {
		t.Fatalf("%+v %v", take, err)
	}
	original, err := os.ReadFile(shell.answer)
	if err != nil {
		t.Fatal(err)
	}
	if status, body := fetch(a, take.URL); status != 200 || body != string(original) {
		t.Error(status, len(body))
	}
	if takes, err := a.Voices.Takes(); err != nil || len(takes) != 1 || takes[0].URL != take.URL {
		t.Errorf("%+v %v", takes, err)
	}

	v, err := a.Voices.Create(core.NewVoice{Take: take.ID, Name: "Käthe", Language: "de", Agreed: true})
	if err != nil || !shell.saw(EventVoices) {
		t.Fatal(err)
	}
	if v, err = a.Voices.Rename(v.ID, "Tante Käthe"); err != nil {
		t.Fatal(err)
	}
	if list, err := a.Voices.List(); err != nil || len(list) != 1 || list[0] != v {
		t.Errorf("%+v %v", list, err)
	}
	if status, body := fetch(a, v.URL); status != 200 || !strings.HasPrefix(body, "RIFF") {
		t.Error(status)
	}
	if status, _ := fetch(a, take.URL); status != 404 {
		t.Error("the take is still served:", status)
	}
	if err := a.Voices.Delete(v.ID); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{v.URL, "/voices/../settings.json", "/takes/", "/previews/../settings.json", "/previews/x.wav"} {
		if status, _ := fetch(a, url); status != 404 {
			t.Error(url, status)
		}
	}
}

func TestPreviewsAreTemporary(t *testing.T) {
	p := &previews{dir: filepath.Join(t.TempDir(), "previews")}
	var urls []string
	for range keptPreviews + 2 {
		url, err := p.add(func(path string) error { return os.WriteFile(path, nil, 0o600) })
		if err != nil {
			t.Fatal(err)
		}
		urls = append(urls, url)
	}
	files, err := os.ReadDir(p.dir)
	if err != nil || len(files) != keptPreviews || "/previews/"+files[0].Name() == urls[0] {
		t.Error(len(files), err)
	}
	if _, err := p.add(func(string) error { return core.ErrCancelled }); err != core.ErrCancelled {
		t.Error(err)
	}
	p.clear()
	if _, err := os.Stat(p.dir); !os.IsNotExist(err) {
		t.Error(err)
	}
}

// TestMicrophone needs a microphone that hears the speakers, see docs/BUILDING.md.
func TestMicrophone(t *testing.T) {
	if os.Getenv("TT_AUDIO_LOOPBACK") == "" {
		t.Skip("set TT_AUDIO_LOOPBACK=1 if this computer has one that hears its speakers")
	}
	a, shell := newTestApp(t)
	found, err := a.Voices.AskMicrophone(t.Context())
	if err != nil || len(found.List) == 0 || found.Access == "" {
		t.Fatalf("%+v %v", found, err)
	}
	t.Logf("%+v", found)
	if err := a.Voices.Record(found.List[0].ID, "en"); err != nil {
		t.Fatal(err)
	}
	wantUserError(t, a.Voices.Record("", "en"), "already running")
	_, err = a.openPlayer(24000)
	wantUserError(t, err, "while the microphone is on")

	player, err := a.sound.NewPlayer(sound.PlayerOptions{SampleRate: 24000}) // someone in the room
	if err != nil {
		t.Fatal(err)
	}
	player.Append(talk(8, 24000))
	player.Finish()
	if err := player.Play(); err != nil {
		t.Fatal(err)
	}
	<-player.Done()
	player.Close()
	take, err := a.Voices.StopRecording()
	if err != nil || !take.Usable || take.Seconds < 7.5 || !shell.saw(EventRecording) {
		t.Fatalf("%+v %v", take.Findings, err)
	}
	t.Logf("%.1f s, %+v", take.Seconds, take.Findings)

	if player, err := a.openPlayer(24000); err != nil {
		t.Error("still thought to be recording:", err)
	} else {
		player.Close()
	}
	if err := a.Voices.Record("zz", "en"); err == nil || a.micOn.Load() {
		t.Error("bad microphone accepted")
	}
	if err := a.Voices.Record("", "en"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	a.PageLoaded()
	if a.micOn.Load() {
		t.Error("still on after the page was loaded again")
	}
	if err := a.Voices.Record("", "en"); err != nil {
		t.Fatal(err)
	}
	if err := a.Voices.CancelRecording(); err != nil {
		t.Error(err)
	}
	if takes, err := a.Voices.Takes(); err != nil || len(takes) != 1 { // silence is not kept
		t.Error(len(takes), err)
	}
	if err := a.Voices.Record("", "en"); err != nil {
		t.Fatal(err)
	}
	a.Close() // must not wait for the recording to end by itself
	wantUserError(t, a.Voices.Record("", "en"), "closing")
}

// TestCancelledPreview must not answer with an error, which nothing could catch.
func TestCancelledPreview(t *testing.T) {
	a, _ := newTestApp(t)
	r := core.SynthRequest{Model: "pocket", Variant: "standard", Language: "en", Voice: "alba", Text: "Hello."}
	if _, err := a.Voices.Preview(t.Context(), r); err == nil {
		t.Error("no error without the model")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if url, err := a.Voices.Preview(ctx, r); url != "" || err != nil {
		t.Errorf("%q %v", url, err)
	}
}

// TestRealClone goes from a recording to a clip with a cloned voice.
func TestRealClone(t *testing.T) {
	const (
		joke = "That was a damn good fucking joke, you lucky bastard."
		rest = "Holy shit, I laughed my ass off."
	)
	recording := filepath.Join(os.Getenv("TT_MODELS"), "kyutai", "tts-voices", "vctk", "p228_023_enhanced.wav")
	if _, err := os.Stat(recording); os.Getenv("TT_MODELS") == "" || err != nil {
		t.Skip("TT_MODELS has no recording to clone")
	}
	for _, c := range []struct{ model, variant string }{{"pocket", "standard"}} {
		t.Run(c.model, func(t *testing.T) {
			a, shell := newTestApp(t)
			choice := core.Choice{Variant: c.variant, Language: "en", Cloning: true}
			install(t, a, c.model, choice)
			if plan, err := a.Models.Plan(c.model, choice); err != nil || !plan.Ready {
				t.Fatalf("%+v %v", plan, err)
			}
			take, err := a.Voices.AddRecording(recording)
			if err != nil || len(take.Findings) > 0 {
				t.Fatal(take.Findings, err)
			}
			req := core.SynthRequest{Model: c.model, Variant: c.variant, Language: "en", Format: "wav", Seed: 5, Text: "Hello. Did you expect that I sound like this?"}
			for _, clone := range []string{"take:" + take.ID, "take:" + take.ID + ":level"} {
				req.Clone = clone
				began := time.Now()
				url, err := a.Voices.Preview(t.Context(), req)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("preview after %.1f s", time.Since(began).Seconds())
				hearPreview(t, a, url, req.Text)
			}
			if clips, err := a.library.List(); err != nil || len(clips) > 0 {
				t.Error("the preview is in the history", err)
			}

			v, err := a.Voices.Create(core.NewVoice{Take: take.ID, Name: "Student", Language: "en", Level: true, Agreed: true})
			if err != nil {
				t.Fatal(err)
			}
			req.Clone, req.Text = v.ID, joke+" [pause 1s] "+rest
			if check, err := a.Synth.Check(req); err != nil || !check.Fits {
				t.Fatalf("%+v %v", check, err)
			}
			if _, err := a.Synth.Generate(req); err != nil {
				t.Fatal(err)
			}
			end := shell.end(t)
			if end.State != core.JobDone || end.Clip.VoiceName != "Student" {
				t.Fatalf("%s %+v", end.Error, end.Clip)
			}
			t.Logf("%.1f s of sound in %.1f s, first sound %.2f s", end.Clip.Seconds, end.Clip.SpentSecs, end.Trace.FirstSound)
			hear(t, a, *end.Clip, []string{joke, rest})

			if err := a.Voices.Delete(v.ID); err != nil {
				t.Fatal(err)
			}
			_, err = a.Synth.Redo(end.Clip.ID, 0, true)
			wantUserError(t, err, "The voice Student was deleted")
			hear(t, a, *end.Clip, []string{joke, rest})
		})
	}
}

func hearPreview(t *testing.T, a *App, url, text string) {
	t.Helper()
	status, body := fetch(a, url)
	if status != http.StatusOK {
		t.Fatal(url, status)
	}
	path := filepath.Join(t.TempDir(), "preview.wav")
	write(t, path, body)
	c, err := sound.Load(path, voices.MaxLength)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TT_ASR") == "" {
		return
	}
	if errors := enginetest.WordErrors(t, c.PCM, c.SampleRate, text, "en"); errors > 0.12 {
		t.Errorf("%.0f %% of the words are wrong", errors*100)
	}
}
