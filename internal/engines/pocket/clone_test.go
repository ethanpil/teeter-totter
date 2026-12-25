package pocket

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
)

// tone is loud for the first 60 % and nearly silent after that, as in the
// golden file.
func tone(seconds float64) []float32 {
	pcm := make([]float32, int(24000*seconds))
	for i := range pcm {
		at := float64(i) / 24000
		v := 0.5*math.Sin(2*math.Pi*220*at) + 0.25*math.Sin(2*math.Pi*1750*at)
		if i >= int(float64(len(pcm))*0.6) {
			v *= 0.001
		}
		pcm[i] = float32(v)
	}
	return pcm
}

func TestEndOnPause(t *testing.T) {
	g := readJSON[struct {
		Cases []struct {
			Seconds float64 `json:"sec"`
			Samples int     `json:"n_out"`
			RMS     float64
		} `json:"end_on_pause"`
	}](t, "testdata/audio.json")
	for _, c := range g.Cases {
		pcm := tone(c.Seconds)
		before := slices.Clone(pcm)
		got := endOnPause(pcm, 24000)
		if len(got) != c.Samples || math.Abs(rms(got)-c.RMS) > 1e-6 {
			t.Errorf("%v s: %d samples with rms %v, want %d with %v", c.Seconds, len(got), rms(got), c.Samples, c.RMS)
		}
		if !slices.Equal(pcm, before) {
			t.Error("the recording itself was changed")
		}
	}
}

func TestShorten(t *testing.T) {
	pcm := make([]float32, 12*24000)
	for i := range pcm {
		pcm[i] = float32(0.3 * math.Sin(float64(i)/20))
	}
	clear(pcm[9*24000 : 9*24000+7200]) // a pause of 0.3 s after 9 s
	for _, c := range []struct{ limit, least, most float64 }{
		{10, 9, 9.3}, // in the pause
		{8, 6, 8},    // no pause near
		{12, 12, 12}, // short enough
		{30, 12, 12},
	} {
		if got := float64(len(shorten(pcm, 24000, c.limit))) / 24000; got < c.least || got > c.most {
			t.Errorf("limit %v s: %v s left", c.limit, got)
		}
	}
}

func TestLoadRecording(t *testing.T) {
	c := cloner{bundle: &bundle{SampleRate: 24000, SamplesPerFrame: 1920}}
	pcm, err := c.load(enginetest.Recording(t, t.TempDir(), tone(1.003), 24000), recording{10, true})
	if err != nil || len(pcm) != 17280 {
		t.Errorf("%d samples, %v", len(pcm), err)
	}
	pcm, err = c.load(enginetest.Recording(t, t.TempDir(), tone(0.5), 24000), recording{10, false})
	if err != nil || len(pcm) != 7*1920 {
		t.Errorf("%d samples, %v", len(pcm), err)
	}
	for name, file := range map[string]string{
		"missing": filepath.Join(t.TempDir(), "gone.wav"),
		"damaged": write(t, "a.wav", []byte("RIFF")),
		"empty":   enginetest.Recording(t, t.TempDir(), nil, 24000),
	} {
		var forPeople *core.UserError
		if _, err := c.load(file, recording{10, true}); !errors.As(err, &forPeople) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

const sentence = "The old lighthouse keeper walked slowly down to the harbour, and waited for the evening train."

// TestClone has the model copy two of its own voices from their sound.
func TestClone(t *testing.T) {
	spec := enginetest.Spec(t, "pocket")
	for _, variant := range spec.Variants {
		t.Run(variant.ID, func(t *testing.T) {
			choice := core.Choice{Variant: variant.ID, Language: "en", Cloning: true}
			e := enginetest.Load(t, spec, choice)
			pitches := map[string]float64{}
			for _, id := range []string{"azelma", "charles"} {
				in := enginetest.Input(spec, choice, sentence)
				in.Voice = id
				original, _ := enginetest.Speak(t, e, in)
				dir := t.TempDir()
				in.Voice, in.Clone = "", &core.Clone{ID: id, WAV: enginetest.Recording(t, dir, original, 24000), CacheDir: dir}
				in.Spans[0].Text = "Nobody had thought to bring an umbrella."
				copied, _ := enginetest.Speak(t, e, in)
				was, is := enginetest.Pitch(original, 24000), enginetest.Pitch(copied, 24000)
				t.Logf("%s: pitch %.0f Hz, copied %.0f Hz", id, was, is)
				if is < was*0.8 || is > was*1.25 {
					t.Errorf("%s: pitch %v, want about %v", id, is, was)
				}
				pitches[id] = is
			}
			if pitches["azelma"] < 1.3*pitches["charles"] {
				t.Errorf("the copies sound alike: %v", pitches)
			}
		})
	}
}

// TestCloneCache checks that a voice is encoded once, and again when the file
// was damaged.
func TestCloneCache(t *testing.T) {
	spec := enginetest.Spec(t, "pocket")
	choice := core.Choice{Variant: "tiny", Language: "en", Cloning: true}
	o := enginetest.Options(t, spec, choice)
	encoder, find := 0, o.File
	hide := false
	o.File = func(path string) (string, error) {
		if i := slices.IndexFunc(spec.Files, func(f core.File) bool { return f.Path == path }); spec.Files[i].Cloning {
			encoder++
			if hide {
				return "", os.ErrNotExist
			}
		}
		return find(path)
	}
	dir := t.TempDir()
	recorded := enginetest.Recording(t, dir, tone(6), 24000)
	cache := filepath.Join(dir, "cache")
	if err := os.Mkdir(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	speak := func() ([]float32, core.Trace, error) {
		e, err := open(t.Context(), o)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := e.Close(); err != nil {
				t.Error(err)
			}
		}()
		in := enginetest.Input(spec, choice, "Hello there.")
		in.Clone = &core.Clone{ID: "x", WAV: recorded, CacheDir: cache}
		var pcm []float32
		trace, err := e.Speak(t.Context(), in, func(p []float32) error { pcm = append(pcm, p...); return nil })
		return pcm, trace, err
	}
	first, _, err := speak()
	if err != nil || encoder != 1 {
		t.Fatalf("encoded %d times, %v", encoder, err)
	}
	hide = true
	second, _, err := speak()
	if err != nil || encoder != 1 || !slices.Equal(first, second) {
		t.Fatalf("encoded %d times, the same sound: %v, %v", encoder, slices.Equal(first, second), err)
	}
	files, err := filepath.Glob(filepath.Join(cache, "pocket-v*.bin"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	if err := os.WriteFile(files[0], []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	var forPeople *core.UserError
	if _, _, err := speak(); !errors.As(err, &forPeople) {
		t.Errorf("no encoder: got %v", err)
	}
	hide = false
	third, _, err := speak()
	if err != nil || encoder != 3 || !slices.Equal(first, third) {
		t.Errorf("encoded %d times, the same sound: %v, %v", encoder, slices.Equal(first, third), err)
	}
	if err := errors.Join(os.RemoveAll(cache), os.WriteFile(cache, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	fourth, trace, err := speak()
	if err != nil || len(trace.Notes) == 0 || !strings.Contains(trace.Notes[0], "could not be kept") || !slices.Equal(first, fourth) {
		t.Errorf("a cache that cannot be written: %q, %v", trace.Notes, err)
	}
}
