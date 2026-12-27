package voices

import (
	"bytes"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/text"
)

const testRate = 16000

// babble has the rhythm of speech: syllables with the pitch of a voice over a
// very quiet room. A stop is silent.
func babble(seconds float64, stops ...span) []float32 {
	random := rand.New(rand.NewPCG(1, 2))
	loud := 1.0
	out := make([]float32, int(seconds*testRate))
	for i := range out {
		if i%(testRate/100) == 0 { // no two waves of a voice are equally high
			loud = 0.3 + 0.7*math.Pow(random.Float64(), 3)
		}
		at := float64(i) / testRate
		v := 0.0005 * math.Sin(2*math.Pi*50*at*math.Sin(at)) // the room
		if !slices.ContainsFunc(stops, func(s span) bool { return at >= float64(s.from) && at < float64(s.to) }) {
			syllable := math.Abs(math.Sin(math.Pi * 2 * at))
			v += 0.5 * syllable * loud * math.Sin(2*math.Pi*(180+20*math.Sin(3*at))*at)
		}
		out[i] = float32(v)
	}
	return out
}

func clip(pcm []float32) sound.Clip { return sound.Clip{PCM: pcm, SampleRate: testRate} }

// silent marks the seconds from a to b.
func silent(a, b int) span { return span{a, b} }

func TestFindings(t *testing.T) {
	for _, c := range []struct {
		name string
		clip sound.Clip
		want []string // kinds with severities
	}{
		{"clean", clip(babble(14, silent(0, 1), silent(13, 14))), nil},
		{"nothing", clip(nil), []string{"silence error"}},
		{"a click", clip(append(make([]float32, 3*testRate), 1, -1, 1)), []string{"silence error"}},
		{"silent file", clip(make([]float32, 9*testRate)), []string{"silence error"}},
		{"too short", clip(babble(6, silent(0, 1), silent(5, 6))), []string{"short error"}},
		{"short", clip(babble(10, silent(0, 1), silent(9, 10))), []string{"short warning"}},
		{"quiet", gain(clip(babble(14, silent(0, 1), silent(13, 14))), -20), []string{"quiet warning"}},
		{"cut off", clip(babble(15, silent(7, 8))[2000 : 14*testRate+2000]), []string{"cut warning", "cut warning"}},
		{"stop", clip(babble(18, silent(0, 1), silent(7, 10), silent(17, 18))), []string{"gaps warning"}},
		{"stops", clip(babble(40, silent(0, 1), silent(7, 20), silent(27, 40))), []string{"gaps warning"}},
		{"silence", clip(babble(30, silent(0, 1), silent(7, 23), silent(29, 30))), []string{"silence warning"}},
		{"long", clip(babble(50, silent(0, 1), silent(28, 29), silent(49, 50))), []string{"long info"}},
	} {
		for _, opened := range []bool{false, true} {
			var got []string
			for _, f := range listen(c.clip).findings(opened) {
				got = append(got, f.Kind+" "+f.Severity)
				if f.Message == "" || strings.HasSuffix(f.Message, ".") != strings.Contains(f.Message, ". ") {
					t.Errorf("%q", f.Message)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("%s: %v, want %v", c.name, got, c.want)
			}
		}
	}
}

// TestPartForTheModels checks which part is used, to a frame.
func TestPartForTheModels(t *testing.T) {
	for _, c := range []struct {
		name     string
		pcm      []float32
		from, to float64 // seconds
	}{
		{"silence around it", babble(20, silent(0, 3), silent(16, 20)), 3 - margin, 16 + margin},
		{"no silence", babble(12), 0, 12},
		{"too long, with a pause", babble(50, silent(0, 1), silent(28, 29)), 1 - margin, 28 + margin},
		{"too long, without one", babble(50, silent(0, 1)), 1 - margin, 31 + margin},
	} {
		h := listen(clip(c.pcm))
		from, to := float64(h.from)/testRate, float64(h.to)/testRate
		if math.Abs(from-c.from) > 0.2 || math.Abs(to-c.to) > 0.1 { // syllables begin softly
			t.Errorf("%s: %.2f to %.2f s, want %.2f to %.2f", c.name, from, to, c.from, c.to)
		}
	}
}

func TestScripts(t *testing.T) {
	spec := core.ModelSpec{Chunk: core.Chunk{Target: 200, Max: 400, Gap: 0.3}}
	var languages []string
	for _, s := range Scripts() {
		languages = append(languages, s.Language)
		plan := text.Plan(s.Text, text.Options{Spec: &spec, Language: s.Language})
		if secs := text.Estimate(plan, s.Language, 1, 0.3); math.Abs(secs-25) > 5 {
			t.Errorf("%s takes about %.0f s, not 25", s.Name, secs)
		}
		if strings.Count(s.Text, "?") != 1 || strings.Contains(s.Text, "!") {
			t.Errorf("%s: %s", s.Name, s.Text)
		}
	}
	if want := []string{"en", "fr", "de", "es", "it", "pt", "nl"}; !slices.Equal(languages, want) {
		t.Error(languages)
	}
}

func newShelf(t *testing.T) *Shelf {
	t.Helper()
	root := filepath.Join(t.TempDir(), "Stimmen ✓")
	return Open(filepath.Join(root, "voices"), filepath.Join(root, "takes"))
}

func goodClip() sound.Clip { return clip(babble(14, silent(0, 1), silent(13, 14))) }

func addTake(t *testing.T, s *Shelf) core.Take {
	t.Helper()
	take, err := s.AddRecorded(goodClip(), "en")
	if err != nil || !take.Usable || len(take.Findings) > 0 || len(take.Peaks) != maxPeaks {
		t.Fatal(take.Findings, err)
	}
	return take
}

func addVoice(t *testing.T, s *Shelf, name string) core.ClonedVoice {
	t.Helper()
	v, err := s.Create(core.NewVoice{Take: addTake(t, s).ID, Name: name, Language: "en", Agreed: true})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func names(t *testing.T, s *Shelf) []string {
	t.Helper()
	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, v := range list {
		out = append(out, v.Name)
	}
	return out
}

func wantMessage(t *testing.T, err error, part string) {
	t.Helper()
	var known *core.UserError
	if !errors.As(err, &known) || !strings.Contains(known.Message, part) {
		t.Errorf("want a message with %q, got %v", part, err)
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

// TestVoiceFromFile opens a file, makes a voice of it, and follows it to its end.
func TestVoiceFromFile(t *testing.T) {
	s := newShelf(t)
	file := filepath.Join(t.TempDir(), "Oma Zoë.WAV")
	if err := saveWAV(file, goodClip()); err != nil {
		t.Fatal(err)
	}
	take, err := s.Add(file)
	if err != nil || take.Source != "Oma Zoë.WAV" || !take.Usable {
		t.Fatalf("%+v %v", take, err)
	}
	v, err := s.Create(core.NewVoice{Take: take.ID, Name: "  Oma \n Zoë ", Language: "de", Level: true, Agreed: true})
	if err != nil || v.Name != "Oma Zoë" || !v.Level || v.Agreed == 0 || math.Abs(v.Seconds-12.4) > 0.1 {
		t.Fatalf("%+v %v", v, err)
	}
	if takes, err := s.Takes(); err != nil || len(takes) != 0 {
		t.Error("the take is still there:", takes, err)
	}

	c, name, err := s.Clone(v.ID)
	if err != nil || name != "Oma Zoë" || c.ID != v.ID {
		t.Fatal(c, name, err)
	}
	heard, err := sound.Load(c.WAV, MaxLength)
	if err != nil || heard.SampleRate != 24000 || math.Abs(heard.Seconds()-v.Seconds) > 0.01 {
		t.Error(heard.SampleRate, heard.Seconds(), err)
	}
	if l := sound.Loudness(heard.PCM, heard.SampleRate); math.Abs(l-evenLevel) > 0.5 {
		t.Error("loudness", l)
	}
	kept := filepath.Join(s.voice(v.ID), "recording.wav")
	if !bytes.Equal(read(t, kept), read(t, file)) {
		t.Error("the original was changed")
	}

	before := read(t, c.WAV)
	if err := os.Remove(c.WAV); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Clone(v.ID); err != nil || !bytes.Equal(before, read(t, c.WAV)) {
		t.Error("not made again from the original:", err)
	}
	if err := errors.Join(os.Remove(c.WAV), os.Remove(kept)); err != nil {
		t.Fatal(err)
	}
	if list, err := s.List(); err != nil || len(list) != 1 || !list[0].Missing {
		t.Error(list, err)
	}
	_, _, err = s.Clone(v.ID)
	wantMessage(t, err, "The recording of Oma Zoë is missing")
	if err := s.Delete(v.ID); err != nil {
		t.Error(err)
	}
}

func TestCreateRefused(t *testing.T) {
	s := newShelf(t)
	addVoice(t, s, "Ann")
	addVoice(t, s, "Zo\u00eb")
	take := addTake(t, s)
	bad, err := s.AddRecorded(clip(babble(4)), "en")
	if err != nil || bad.Usable {
		t.Fatal(bad, err)
	}
	for _, c := range []struct {
		new  core.NewVoice
		want string
	}{
		{core.NewVoice{Take: take.ID, Name: "Bob", Language: "en"}, "Confirm that"},
		{core.NewVoice{Take: take.ID, Name: " \t", Language: "en", Agreed: true}, "Enter a name"},
		{core.NewVoice{Take: take.ID, Name: "ANN", Language: "en", Agreed: true}, "ANN already exists"},
		{core.NewVoice{Take: take.ID, Name: "Zoe\u0308", Language: "en", Agreed: true}, "Zo\u00eb already exists"},
		{core.NewVoice{Take: take.ID, Name: strings.Repeat("ü", maxName+1), Language: "en", Agreed: true}, "too long"},
		{core.NewVoice{Take: take.ID, Name: "Bob", Language: "../x", Agreed: true}, "Choose the language"},
		{core.NewVoice{Take: "../voices", Name: "Bob", Language: "en", Agreed: true}, "recording is missing"},
		{core.NewVoice{Take: bad.ID, Name: "Bob", Language: "en", Agreed: true}, "Too little speech"},
	} {
		_, err := s.Create(c.new)
		wantMessage(t, err, c.want)
	}
	if got := names(t, s); !slices.Equal(got, []string{"Ann", "Zo\u00eb"}) {
		t.Error(got)
	}
	if v, err := s.Create(core.NewVoice{Take: take.ID, Name: "Jo\u0308rg", Language: "en", Agreed: true}); err != nil || v.Name != "J\u00f6rg" {
		t.Error("letters and their accents belong together:", v, err)
	}
}

func TestRenameAndDelete(t *testing.T) {
	s := newShelf(t)
	b, a := addVoice(t, s, "bob"), addVoice(t, s, "Ann")
	if got := names(t, s); !slices.Equal(got, []string{"Ann", "bob"}) {
		t.Error(got)
	}
	_, err := s.Rename(a.ID, "Bob")
	wantMessage(t, err, "already exists")
	if v, err := s.Rename(b.ID, "Bob"); err != nil || v.Name != "Bob" || v.ID != b.ID {
		t.Error(v, err) // another spelling of its own name
	}
	if err := s.Delete(a.ID); err != nil {
		t.Fatal(err)
	}
	wantMessage(t, s.Delete(a.ID), "isn't available")
	wantMessage(t, s.Delete(".."), "isn't available")
	if got := names(t, s); !slices.Equal(got, []string{"Bob"}) {
		t.Error(got)
	}
	if left, err := os.ReadDir(s.voices); err != nil || len(left) != 1 {
		t.Error(left, err)
	}
}

// TestDamagedFolders must not hide the voices that are fine.
func TestDamagedFolders(t *testing.T) {
	s := newShelf(t)
	good := addVoice(t, s, "Ann")
	put(t, filepath.Join(s.voices, "halfwritten", "recording.wav"), "RIFF")
	put(t, filepath.Join(s.voices, "damaged", voiceFile), `{"name": "Bo`)
	put(t, filepath.Join(s.voices, "nameless", voiceFile), `{}`)
	put(t, filepath.Join(s.voices, "Not ours", voiceFile), `{"name": "Eve"}`)
	put(t, filepath.Join(s.voices, "a file"), "")
	put(t, filepath.Join(s.voices, trash+"old", voiceFile), `{"name": "Old"}`)
	put(t, filepath.Join(s.takes, "nothing", takeFile), `{}`)
	remains, begun, more := newID(), newID(), newID()
	put(t, filepath.Join(s.voices, remains, cacheFolder, "model.bin"), "a voice")
	put(t, filepath.Join(s.takes, remains, plainFolder, modelFile), "RIFF")
	put(t, filepath.Join(s.takes, begun, ".tmp-1"), "RIFF") // may be all there is of a recording
	put(t, filepath.Join(s.voices, more, cacheFolder, "model.bin"), "a voice")
	put(t, filepath.Join(s.voices, more, "anna.wav"), "RIFF")
	put(t, filepath.Join(s.voices, "backup", "anna.wav"), "RIFF")
	put(t, filepath.Join(s.voices, "voices", good.ID, "recording.wav"), "RIFF")
	put(t, filepath.Join(s.takes, "mp3", "recording.mp3"), "ID3")
	if got := names(t, s); !slices.Equal(got, []string{"Ann"}) {
		t.Error(got)
	}
	_, _, err := s.Clone("damaged")
	wantMessage(t, err, "damaged")
	if takes, err := s.Takes(); err != nil || len(takes) != 0 {
		t.Error(takes, err)
	}
	if err := s.Delete("damaged"); err != nil { // the person may want to be rid of it
		t.Error(err)
	}

	again := Open(s.voices, s.takes)
	if _, _, err := again.Clone(good.ID); err != nil {
		t.Error(err)
	}
	for path, stays := range map[string]bool{
		s.voice(trash + "old"): false, s.voice(remains): false, s.take(remains): false,
		s.voice("halfwritten"): true, s.voice("nameless"): true, s.voice("Not ours"): true, s.take("mp3"): true, s.take("nothing"): true,
		s.take(begun): true, s.voice(more): true, s.voice("backup"): true, s.voice("voices"): true,
	} {
		if exists(path) != stays {
			t.Errorf("%s: want it there: %v", path, stays)
		}
	}
}

// TestTakesOutliveTheApp also covers a crash before a take was described.
func TestTakesOutliveTheApp(t *testing.T) {
	s := newShelf(t)
	first, second := addTake(t, s), addTake(t, s)
	put(t, filepath.Join(s.take(second.ID), takeFile), "{")

	s = Open(s.voices, s.takes)
	takes, err := s.Takes()
	if err != nil || len(takes) != 2 {
		t.Fatal(takes, err)
	}
	if takes[0].Language+takes[1].Language != "en" { // the damaged one does not know any more
		t.Error("languages:", takes[0].Language, takes[1].Language)
	}
	for _, got := range takes {
		if !got.Usable || len(got.Peaks) != maxPeaks || got.Created < first.Created-1000 {
			t.Error(got.ID, got.Findings, got.Created)
		}
	}
	if path, err := s.TakeFile(second.ID); err != nil || filepath.Base(path) != "recording.wav" {
		t.Error(path, err)
	}
	if err := s.Discard(first.ID); err != nil {
		t.Fatal(err)
	}
	wantMessage(t, s.Discard(first.ID), "is missing")
	if takes, err := s.Takes(); err != nil || len(takes) != 1 || takes[0].ID != second.ID {
		t.Error(takes, err)
	}
}

func TestCloneOfTake(t *testing.T) {
	s := newShelf(t)
	take, err := s.AddRecorded(gain(goodClip(), -12), "en")
	if err != nil {
		t.Fatal(err)
	}
	loudness := func(ref string) float64 {
		t.Helper()
		c, _, err := s.Clone(ref)
		if err != nil {
			t.Fatal(err)
		}
		if st, err := os.Stat(c.CacheDir); err != nil || !st.IsDir() || !validCacheID(c.ID) {
			t.Error(c, err)
		}
		heard, err := sound.Load(c.WAV, MaxLength)
		if err != nil {
			t.Fatal(err)
		}
		return sound.Loudness(heard.PCM, heard.SampleRate)
	}
	plain, level := loudness("take:"+take.ID), loudness("take:"+take.ID+":level")
	if level < plain+3 || math.Abs(level-evenLevel) > 0.5 {
		t.Error(plain, level)
	}
	for ref, want := range map[string]string{
		"take:": "recording is missing", "take:gone": "recording is missing", "take:../../x": "recording is missing",
		"gone": "voice isn't available", "": "voice isn't available",
	} {
		_, _, err := s.Clone(ref)
		wantMessage(t, err, want)
		if !errors.Is(err, ErrNoVoice) {
			t.Errorf("%q: %v", ref, err)
		}
	}
}

// validCacheID holds for what is a folder name on every system.
func validCacheID(id string) bool { return !strings.ContainsAny(id, `:/\ `) }

func TestAddRefused(t *testing.T) {
	s := newShelf(t)
	dir := t.TempDir()
	file := func(name, content string) string {
		put(t, filepath.Join(dir, name), content)
		return filepath.Join(dir, name)
	}
	long := filepath.Join(dir, "long.wav")
	if err := saveWAV(long, sound.Clip{PCM: make([]float32, 301*8000), SampleRate: 8000}); err != nil {
		t.Fatal(err)
	}
	huge := file("huge.wav", "RIFF")
	if err := os.Truncate(huge, maxFile+1); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		filepath.Join(dir, "gone.wav"): "gone.wav still exists", dir: "Use a WAV or MP3", huge: "larger than",
		file("notes.txt", "Hello, this is a text."): "Use a WAV or MP3", file("empty.mp3", ""): "Use a WAV or MP3", long: "Use up to 5 minutes",
	} {
		_, err := s.Add(path)
		wantMessage(t, err, want)
	}
	if exists(s.takes) {
		t.Error("something was kept")
	}
}

// TestNoRoomForVoices puts a file where the folder should be.
func TestNoRoomForVoices(t *testing.T) {
	s := newShelf(t)
	take := addTake(t, s)
	put(t, s.voices, "in the way")
	_, err := s.Create(core.NewVoice{Take: take.ID, Name: "Ann", Language: "en", Agreed: true})
	var known *core.UserError
	if !errors.As(err, &known) {
		t.Error(err)
	}
	if takes, err := s.Takes(); err != nil || len(takes) != 1 {
		t.Error("the take was lost:", takes, err)
	}
	put(t, filepath.Join(filepath.Dir(s.voices), "blocked"), "")
	blocked := Open(s.voices, filepath.Join(filepath.Dir(s.voices), "blocked"))
	if _, err = blocked.AddRecorded(goodClip(), "en"); !errors.As(err, &known) {
		t.Error(err)
	}
}

func TestVoiceFileHasNoAddress(t *testing.T) {
	s := newShelf(t)
	v := addVoice(t, s, "Ann")
	var saved core.ClonedVoice
	if err := readJSON(filepath.Join(s.voice(v.ID), voiceFile), &saved); err != nil || saved.URL != "" || saved.ID != v.ID {
		t.Error(err, saved)
	}
}
