package catalog

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	builtin "github.com/ethanpil/teeter-totter/catalog"
	"github.com/ethanpil/teeter-totter/internal/core"
)

// sample is a small model with everything that can refer to something else.
func sample() *core.ModelSpec {
	sum := strings.Repeat("ab", 32)
	return &core.ModelSpec{
		ID: "tiny", Name: "Tiny", Engine: "fake", SampleRate: 24000,
		Licence:   core.Licence{Name: "MIT", URL: "https://example.org/licence"},
		Languages: []core.Language{{Code: "en-US", Name: "English"}, {Code: "fr", Name: "French"}}, DefaultLanguage: "en-US",
		Controls: []core.Control{
			{ID: "speed", Label: "Speed", Type: "range", Min: 0.5, Max: 2, Step: 0.1, Default: 1, Shared: "speed"},
			{ID: "steps", Label: "Steps", Type: "select", Default: 5, Options: []core.Option{{Value: 5, Label: "Fast"}}},
			{ID: "even", Label: "Even", Type: "toggle", Default: 1},
		},
		Tags:     []core.Tag{{ID: "laugh", Text: "<laugh>", Label: "Laugh"}},
		Variants: []core.Variant{{ID: "full", Label: "Full", PeakMemoryMB: 300, Recommended: true}, {ID: "small", Label: "Small", PeakMemoryMB: 200}},
		Voices: []core.Voice{
			{ID: "ann", Name: "Ann", Languages: []string{"en-US"}, Default: true, Defaults: map[string]float64{"speed": 1.2}},
			{ID: "bea", Name: "Bea", Languages: []string{"fr"}, Default: true, Speakers: []core.Speaker{{ID: 0}, {ID: 1}}},
		},
		Sources: map[string]core.Source{"hf": {Repo: "a/b", Revision: strings.Repeat("0a", 20)}},
		Files: []core.File{
			{Path: "full.onnx", Bytes: 10, SHA256: sum, Source: "hf", Variants: []string{"full"}},
			{Path: "small.onnx", Bytes: 10, SHA256: sum, Source: "hf", Variants: []string{"small"}},
			{Path: "voices/ann.bin", Bytes: 10, SHA256: sum, Mirror: "tiny-ann.bin", Voices: []string{"ann"}},
			{Path: "voices/bea.bin", Bytes: 10, SHA256: sum, URLs: []string{"https://example.org/bea"}, Languages: []string{"fr"}, Voices: []string{"bea"}},
		},
		Chunk: core.Chunk{Target: 200, Max: 300, Gap: 0.1},
	}
}

func TestValidate(t *testing.T) {
	if err := Validate(sample()); err != nil {
		t.Fatal("the sample must be fine:", err)
	}
	for want, change := range map[string]func(s *core.ModelSpec){
		`id "Tiny!"`:                        func(s *core.ModelSpec) { s.ID = "Tiny!" },
		`id "con"`:                          func(s *core.ModelSpec) { s.ID = "con" },
		"name is missing":                   func(s *core.ModelSpec) { s.Name = "" },
		"licence.name":                      func(s *core.ModelSpec) { s.Licence.Name = "" },
		"homepage":                          func(s *core.ModelSpec) { s.Homepage = "javascript:alert(1)" },
		"sampleRate":                        func(s *core.ModelSpec) { s.SampleRate = 0 },
		"chunk:":                            func(s *core.ModelSpec) { s.Chunk.Max = 5 },
		`defaultLanguage "de"`:              func(s *core.ModelSpec) { s.DefaultLanguage = "de" },
		`"English" is not a usable id`:      func(s *core.ModelSpec) { s.Languages[0].Code = "English" },
		"threads is below 0":                func(s *core.ModelSpec) { s.Threads = -1 },
		"variants: at least one":            func(s *core.ModelSpec) { s.Variants = nil },
		"peakMemoryMB is missing":           func(s *core.ModelSpec) { s.Variants[0].PeakMemoryMB = 0 },
		`variant "small": there is no lang`: func(s *core.ModelSpec) { s.Variants[1].Languages = []string{"de"} },
		`processor feature "AVX3"`:          func(s *core.ModelSpec) { s.Variants[1].Needs = []string{"AVX2", "AVX3"} },
		`language "fr" has no variant`: func(s *core.ModelSpec) {
			s.Variants[0].Languages, s.Variants[1].Languages = []string{"en-US"}, []string{"en-US"}
		},
		"for cloning, which the model":   func(s *core.ModelSpec) { s.Files[0].Cloning = true },
		"chunkMax must not be above":     func(s *core.ModelSpec) { s.Languages[1].ChunkMax = 301 },
		`the voice "ann" does not speak`: func(s *core.ModelSpec) { s.Languages[1].Voice = "ann" },
		"only one can be recommended":    func(s *core.ModelSpec) { s.Variants[1].Recommended = true },
		`type "slider"`:                  func(s *core.ModelSpec) { s.Controls[0].Type = "slider" },
		"min must be below max":          func(s *core.ModelSpec) { s.Controls[0].Min = 2 },
		"the option 5 is listed twice": func(s *core.ModelSpec) {
			s.Controls[1].Options = append(s.Controls[1].Options, core.Option{Value: 5, Label: "Slow"})
		},
		"default 9 is not a possible":      func(s *core.ModelSpec) { s.Controls[1].Default = 9 },
		"step does not fit":                func(s *core.ModelSpec) { s.Controls[0].Step = 0 },
		"shared can only be":               func(s *core.ModelSpec) { s.Controls[0].Shared = "pitch" },
		`"speed" is listed twice`:          func(s *core.ModelSpec) { s.Controls[1].ID = "speed" },
		`tag "laugh" has no text`:          func(s *core.ModelSpec) { s.Tags[0].Text = "" },
		"voices: at least one":             func(s *core.ModelSpec) { s.Voices = nil; s.Files = s.Files[:2] },
		`there is no language "de"`:        func(s *core.ModelSpec) { s.Voices[0].Languages = []string{"de"} },
		`control "pitch", which does not`:  func(s *core.ModelSpec) { s.Voices[0].Defaults = map[string]float64{"pitch": 1} },
		`default 3 is not possible`:        func(s *core.ModelSpec) { s.Voices[0].Defaults["speed"] = 3 },
		`variant "small": default 3`:       func(s *core.ModelSpec) { s.Variants[1].Defaults = map[string]float64{"speed": 3} },
		`already the default voice for fr`: func(s *core.ModelSpec) { s.Voices[0].Languages = nil },
		"speaker 0 is below 0 or listed":   func(s *core.ModelSpec) { s.Voices[1].Speakers[1].ID = 0 },
		`gender "f"`:                       func(s *core.ModelSpec) { s.Voices[0].Gender = "f" },
		"not a branch":                     func(s *core.ModelSpec) { s.Sources["hf"] = core.Source{Repo: "a/b", Revision: "main"} },
		"must look like owner/name": func(s *core.ModelSpec) {
			s.Sources["hf"] = core.Source{Repo: "https://x/y", Revision: strings.Repeat("0a", 20)}
		},
		`"../full.onnx": use a relative`:   func(s *core.ModelSpec) { s.Files[0].Path = "../full.onnx" },
		`"C:/x.onnx": use a relative`:      func(s *core.ModelSpec) { s.Files[0].Path = "C:/x.onnx" },
		`"a\\b.onnx": use a relative`:      func(s *core.ModelSpec) { s.Files[0].Path = `a\b.onnx` },
		`"/etc/x": use a relative`:         func(s *core.ModelSpec) { s.Files[0].Path = "/etc/x" },
		`"a/nul.txt": use a relative`:      func(s *core.ModelSpec) { s.Files[0].Path = "a/nul.txt" },
		`"x.part": use a relative`:         func(s *core.ModelSpec) { s.Files[0].Path = "x.part" },
		`"FULL.onnx" is listed twice`:      func(s *core.ModelSpec) { s.Files[1].Path = "FULL.onnx" },
		"both a file and a folder":         func(s *core.ModelSpec) { s.Files[0].Path = "Voices" },
		"bytes is missing":                 func(s *core.ModelSpec) { s.Files[0].Bytes = 0 },
		"sha256 must be 64":                func(s *core.ModelSpec) { s.Files[0].SHA256 = "" },
		"has no download address":          func(s *core.ModelSpec) { s.Files[0].Source = "" },
		`there is no source "hub"`:         func(s *core.ModelSpec) { s.Files[0].Source = "hub" },
		`"voices/bea.bin" "": only https`:  func(s *core.ModelSpec) { s.Files[3].URLs[0] = "" },
		"only https":                       func(s *core.ModelSpec) { s.Files[3].URLs[0] = "http://example.org/bea" },
		"not a path inside the repository": func(s *core.ModelSpec) { s.Files[0].Remote = "a/../../b" },
		`mirror "a/b"`:                     func(s *core.ModelSpec) { s.Files[0].Mirror = "a/b" },
		`there is no variant "big"`:        func(s *core.ModelSpec) { s.Files[0].Variants = []string{"big"} },
		`there is no voice "zoe"`:          func(s *core.ModelSpec) { s.Files[2].Voices = []string{"zoe"} },
	} {
		s := sample()
		change(s)
		if err := Validate(s); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

func TestVoicesAreNotNeededToDesignThem(t *testing.T) {
	s := sample()
	s.Voices, s.Files = nil, s.Files[:2]
	s.Variants[0].VoiceDesign = true
	if err := Validate(s); err == nil {
		t.Error("the other variant has no voice at all")
	}
	s.Variants[1].VoiceDesign = true
	if err := Validate(s); err != nil {
		t.Error(err)
	}
}

func TestValidateLimitsTheList(t *testing.T) {
	err := Validate(&core.ModelSpec{Files: make([]core.File, 50)})
	if lines := strings.Split(err.Error(), "\n"); len(lines) != maxProblems+1 || !strings.Contains(lines[maxProblems], "more problems") {
		t.Error(err)
	}
}

func TestParseMessages(t *testing.T) {
	for text, want := range map[string]string{
		"":                              "ends too early",
		`{"id": "x"`:                    "ends too early",
		"{\n\"id\": \"x\",\n}":          "line 3",
		"{\n\n\"order\": \"first\"}":    "line 3: order cannot be a string",
		`{"nmae": "x"}`:                 `unknown field "nmae"`,
		`{"id": "x"} {"id": "y"}`:       "after the closing bracket",
		"\xef\xbb\xbf{\"id\": \"BAD\"}": `id "BAD"`,
	} {
		if _, err := parse([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want %q, got %v", text, want, err)
		}
	}
}

func writeSpec(t *testing.T, dir, name string, s *core.ModelSpec) {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadAll(t *testing.T) {
	built, user := t.TempDir(), t.TempDir()
	writeSpec(t, built, "tiny.json", sample())
	own := sample()
	own.ID, own.Order = "mine", -1
	writeSpec(t, user, "a.json", own)
	writeSpec(t, user, "b.json", sample()) // tries to replace the built-in one
	foreign := sample()
	foreign.ID, foreign.Name, foreign.Engine = "odd", "Odd", "warp"
	writeSpec(t, user, "c.json", foreign)
	os.WriteFile(filepath.Join(user, "d.json"), []byte("{oops"), 0o600)
	os.WriteFile(filepath.Join(user, "notes.txt"), []byte("not a model"), 0o600)

	specs, refused, err := loadAll(os.DirFS(built), user, func(e string) bool { return e == "fake" })
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 2 || specs[0].ID != "mine" || !specs[0].Custom || specs[1].Custom {
		t.Errorf("models: %+v", specs)
	}
	all := strings.Join(refused, "\n")
	if len(refused) != 3 || !strings.Contains(all, "already has the id") || !strings.Contains(all, `no engine "warp"`) || !strings.Contains(all, "d.json: line 1") {
		t.Error(all)
	}
	if _, refused, err := loadAll(os.DirFS(built), filepath.Join(user, "none"), func(string) bool { return true }); err != nil || len(refused) != 0 {
		t.Error("a missing user folder is normal:", refused, err)
	}
}

// TestBuiltinModels guards every description shipped with the app.
func TestBuiltinModels(t *testing.T) {
	names, err := fs.Glob(builtin.FS, "*.json")
	if err != nil || len(names) == 0 {
		t.Fatal("no built-in models", err)
	}
	specs, refused, err := readFolder(builtin.FS)
	if err != nil || len(refused) > 0 {
		t.Fatal(refused, err)
	}
	ids := map[string]bool{}
	assets := map[string]string{}
	for _, s := range specs {
		if ids[s.ID] {
			t.Errorf("id %s is used twice", s.ID)
		}
		ids[s.ID] = true
		for _, ch := range choices(s) {
			if len(s.Needed(ch)) == 0 {
				t.Errorf("%s: %+v needs no files", s.ID, ch)
			}
		}
		for _, f := range s.Files {
			if f.Mirror != "" && assets[f.Mirror] != "" && assets[f.Mirror] != f.SHA256 {
				t.Errorf("release asset %s is claimed by two different files", f.Mirror)
			}
			assets[f.Mirror] = f.SHA256
		}
	}
}
