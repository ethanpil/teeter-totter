package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const hub = "owner/tiny-onnx"

func digest(b string) string {
	sum := sha256.Sum256([]byte(b))
	return hex.EncodeToString(sum[:])
}

// tiny describes a model with a copied file, a voice, and a file of our own.
func tiny() *core.ModelSpec {
	file := func(path, content, mirror string) core.File {
		return core.File{Path: path, Bytes: int64(len(content)), SHA256: digest(content), Mirror: mirror}
	}
	spec := &core.ModelSpec{
		ID: "tiny", Name: "Tiny", Engine: "x", Homepage: "https://example.org/tiny",
		Licence: core.Licence{Name: "MIT"}, SampleRate: 24000, Chunk: core.Chunk{Target: 1, Max: 1},
		Languages: []core.Language{{Code: "en", Name: "English"}}, DefaultLanguage: "en",
		Variants: []core.Variant{{ID: "full", Label: "Full", PeakMemoryMB: 1}, {ID: "small", Label: "Small", PeakMemoryMB: 1}},
		Voices:   []core.Voice{{ID: "ann", Name: "Ann", Licence: "CC BY 4.0"}},
		Sources:  map[string]core.Source{"hf": {Repo: hub, Revision: strings.Repeat("a", 40)}},
		Files:    []core.File{file("model.onnx", "model", "tiny-model.onnx"), file("ann.bin", "voice", "tiny-ann.bin"), file("small.onnx", "small", "tiny-small.onnx")},
	}
	spec.Files[0].Source, spec.Files[1].Source = "hf", "hf"
	spec.Files[1].Voices = []string{"ann"}
	return spec
}

func tinyConversions() []conversion {
	return []conversion{{
		Script: "tiny.py", Repo: hub, Revision: strings.Repeat("a", 40),
		Inputs: []input{{"onnx/model.onnx", 5, digest("model")}}, Outputs: map[string]string{"small.onnx": "tiny-small.onnx"},
	}}
}

const tinyNotice = "Tiny from owner/tiny-onnx. Voice ann by Ann. tiny-small.onnx was changed."

// project writes a small project to a folder with an awkward name.
func project(t *testing.T, spec *core.ModelSpec, notice string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "mäkelä 1")
	write := func(name, content string) {
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	write("catalog/tiny.json", string(b))
	write("tools/convert/conversions.json", `[{"script": "tiny.py", "repo": "`+hub+`", "revision": "`+strings.Repeat("a", 40)+`",
		"inputs": [["onnx/model.onnx", 5, "`+digest("model")+`"]], "outputs": {"small.onnx": "tiny-small.onnx"}}]`)
	if notice != "" {
		write("tools/mirror/notices/tiny/NOTICE.txt", notice)
		write("tools/mirror/notices/tiny/LICENSE.txt", "Do what you like.\r\n")
	}
	return root
}

func read(t *testing.T, root string) *inventory {
	t.Helper()
	inv, err := readInventory(root)
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

// TestRealProject guards everything that would be published from this project.
func TestRealProject(t *testing.T) {
	inv := read(t, "../..")
	text := inv.description()
	for _, spec := range inv.models {
		if !strings.Contains(text, "| ["+spec.Name+"](") || !strings.Contains(text, publicURL(inv.notices[spec.ID])) {
			t.Errorf("the description says nothing about %s", spec.Name)
		}
	}
	for _, a := range inv.assets {
		if !strings.HasPrefix(publicURL(a.name), "https://github.com/"+repository+"/releases/download/"+releaseTag+"/") {
			t.Fatalf("the app looks for %s in another release: %s", a.name, publicURL(a.name))
		}
	}
	for _, c := range inv.conversions {
		if _, err := os.Stat(filepath.Join("../convert", c.Script)); err != nil {
			t.Error(err)
		}
	}
}

// The model card is the only place that states the licence of a Piper voice.
func TestPiperCards(t *testing.T) {
	var spec core.ModelSpec
	if err := readJSON("../../catalog/piper.json", &spec); err != nil {
		t.Fatal(err)
	}
	for _, f := range spec.Files {
		if f.Mirror == "" || !strings.HasSuffix(f.Path, ".onnx") {
			continue
		}
		card := strings.TrimSuffix(filepath.Base(f.Path), ".onnx") + ".MODEL_CARD.md"
		b, err := os.ReadFile(filepath.Join("notices/piper", card))
		if err != nil {
			t.Error(err)
			continue
		}
		var want string
		for _, other := range spec.Files {
			if filepath.Base(other.Path) == card {
				want = other.SHA256
			}
		}
		if digest(strings.ReplaceAll(string(b), "\r\n", "\n")) != want {
			t.Errorf("notices/piper/%s is not the card that comes with the voice", card)
		}
	}
}

func TestCollect(t *testing.T) {
	assets, err := collect([]*core.ModelSpec{tiny()}, tinyConversions())
	if err != nil || len(assets) != 3 {
		t.Fatal(assets, err)
	}
	if want := "https://huggingface.co/" + hub + "/resolve/" + strings.Repeat("a", 40) + "/model.onnx"; len(assets[0].urls) != 1 || assets[0].urls[0] != want {
		t.Errorf("the original is at %v, want %s", assets[0].urls, want)
	}
	twin := tiny()
	twin.ID = "twin"
	twin.Files = twin.Files[:1]
	if assets, err := collect([]*core.ModelSpec{tiny(), twin}, tinyConversions()); err != nil || len(assets) != 3 {
		t.Error("two models may share a file:", assets, err)
	}
}

func TestCollectRefuses(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(*core.ModelSpec)
		want   string
	}{
		"space":             {func(s *core.ModelSpec) { s.Files[0].Mirror = "tiny model.onnx" }, "can only have letters"},
		"plus":              {func(s *core.ModelSpec) { s.Files[0].Mirror = "tiny+model.onnx" }, "can only have letters"},
		"accent":            {func(s *core.ModelSpec) { s.Files[0].Mirror = "tugão.onnx" }, "can only have letters"},
		"folder":            {func(s *core.ModelSpec) { s.Files[0].Mirror = "tiny/model.onnx" }, "can only have letters"},
		"dot at the end":    {func(s *core.ModelSpec) { s.Files[0].Mirror = "tiny." }, "can only have letters"},
		"two dots":          {func(s *core.ModelSpec) { s.Files[0].Mirror = "tiny..onnx" }, "can only have letters"},
		"2 GiB":             {func(s *core.ModelSpec) { s.Files[0].Bytes = 2 << 30 }, "too large"},
		"model licence":     {func(s *core.ModelSpec) { s.Licence.NonCommercial = true }, "forbids commercial use"},
		"voice licence":     {func(s *core.ModelSpec) { s.Voices[0].NonCommercial = true }, "licence of the voice ann"},
		"unclear licence":   {func(s *core.ModelSpec) { s.Voices[0].LicenceUnsure = true }, "licence of the voice ann"},
		"no source":         {func(s *core.ModelSpec) { s.Files[0].Source = "" }, "has no source"},
		"two sources":       {func(s *core.ModelSpec) { s.Files[2].Source = "hf" }, "makes it too"},
		"used twice":        {func(s *core.ModelSpec) { s.Files[1].Mirror = "tiny-model.onnx" }, "already used"},
		"differs in case":   {func(s *core.ModelSpec) { s.Files[1].Mirror = "Tiny-Model.onnx" }, "already used"},
		"unused conversion": {func(s *core.ModelSpec) { s.Files = s.Files[:2] }, "makes tiny-small.onnx"},
	} {
		t.Run(name, func(t *testing.T) {
			spec := tiny()
			tt.change(spec)
			if _, err := collect([]*core.ModelSpec{spec}, tinyConversions()); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

func TestNotices(t *testing.T) {
	inv := read(t, project(t, tiny(), tinyNotice))
	first := inv.assets[0]
	if text := string(first.text); !strings.HasPrefix(text, tinyNotice) || !strings.HasSuffix(text, "LICENSE.txt\n\nDo what you like.\n") {
		t.Errorf("got %q", text)
	}
	if first.name != inv.notices["tiny"] || checkName(first.name) != nil {
		t.Errorf("unexpected name %s", first.name)
	}
	if other := read(t, project(t, tiny(), tinyNotice+" More.")).assets[0]; other.name == first.name {
		t.Error("a changed text needs a new name")
	}
	for notice, want := range map[string]string{
		"": "no NOTICE.txt",
		strings.ReplaceAll(tinyNotice, hub, "somebody"):       "say something about " + hub,
		strings.ReplaceAll(tinyNotice, "ann", "a voice"):      "say something about ann",
		strings.ReplaceAll(tinyNotice, "tiny-small", "small"): "say something about tiny-small.onnx",
	} {
		if _, err := readInventory(project(t, tiny(), notice)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", notice, err, want)
		}
	}
}

func TestConversionsAreChecked(t *testing.T) {
	good := `{"script": "a.py", "repo": "o/r", "revision": "` + strings.Repeat("a", 40) + `", "inputs": [["a.onnx", 1, "` + digest("") + `"]], "outputs": {"a": "b"}}`
	for name, change := range map[string][2]string{
		"":               {"", ""},
		"unknown field":  {"script", "scirpt"},
		"branch":         {strings.Repeat("a", 40), "main"},
		"other folder":   {"a.onnx", "../a.onnx"},
		"script outside": {"a.py", "../a.py"},
		"no size":        {`, 1, `, `, 0, `},
		"no checksum":    {digest(""), ""},
		"no outputs":     {`"a": "b"`, ""},
	} {
		file := filepath.Join(t.TempDir(), "conversions.json")
		if err := os.WriteFile(file, []byte("["+strings.Replace(good, change[0], change[1], 1)+"]"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := readConversions(file); (err == nil) != (name == "") {
			t.Errorf("%q: got %v", name, err)
		}
	}
}
