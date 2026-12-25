package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/catalog"
	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/tools/catalogfile"
)

func buildAll(t *testing.T) (core.ModelSpec, source) {
	t.Helper()
	b, err := os.ReadFile("voices.json")
	if err != nil {
		t.Fatal(err)
	}
	var src source
	if err := json.Unmarshal(b, &src); err != nil {
		t.Fatal(err)
	}
	raw := src
	raw.Voices = append([]voice(nil), src.Voices...)
	spec, err := build(src)
	if err != nil {
		t.Fatal(err)
	}
	return spec, raw
}

func TestCatalogFileIsUpToDate(t *testing.T) {
	spec, _ := buildAll(t)
	want, err := catalogfile.Encode(spec)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../catalog/piper.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Error("run: go run ./tools/pipercatalog")
	}
	if err := catalog.Validate(&spec); err != nil {
		t.Error(err)
	}
}

func TestVoices(t *testing.T) {
	spec, src := buildAll(t)
	shown := map[string]*core.Voice{}
	for i := range spec.Voices {
		shown[spec.Voices[i].ID] = &spec.Voices[i]
	}
	for _, v := range src.Voices {
		got := shown[voiceID(v)]
		if (got == nil) != (v.Hide != "") {
			t.Errorf("%s: shown=%v, but hide=%q", v.Key, got != nil, v.Hide)
		}
		if got != nil && (got.NonCommercial != (v.Use == "non-commercial") || got.LicenceUnsure != (v.Use == "unknown")) {
			t.Errorf("%s: wrong licence flags", v.Key)
		}
	}
	mood := shown["de_DE-thorsten_emotional-medium"].Speakers
	if len(mood) != 8 || mood[0].Name != "Neutral" || mood[0].ID != 4 {
		t.Error("the neutral mood should come first:", mood)
	}
	if v := shown["sr_RS-serbski_institut-medium"]; v.Languages[0] != "wen" || v.Speakers[0].Name != "Lower Sorbian" {
		t.Errorf("Sorbian voice: %+v", v)
	}
	if v := shown["pt_PT-tugao-medium"]; v == nil || !strings.Contains(v.SampleURL, "tug%C3%A3o") {
		t.Errorf("Tugão: %+v", v)
	}
	if v := shown[hebrew]; v == nil || !v.NonCommercial || !strings.Contains(v.Description, "political") {
		t.Errorf("Hebrew voice: %+v", v)
	}
	featured := 0
	for _, v := range spec.Voices {
		if v.Featured {
			featured++
			if v.NonCommercial || v.LicenceUnsure {
				t.Errorf("%s is recommended, but its licence is not clear", v.ID)
			}
		}
	}
	if featured != 13 {
		t.Errorf("%d recommended voices", featured)
	}
}

func TestVowelHelpers(t *testing.T) {
	spec, _ := buildAll(t)
	for voice, helper := range map[string]string{
		hebrew: "vowels-he/nakdimon.onnx", "ar_JO-clartts-medium": "vowels-ar/tashkeel.onnx",
		"ar_JO-kareem-low": "vowels-ar/tashkeel.onnx", "ar_JO-kareem-medium": "vowels-ar/tashkeel.onnx",
	} {
		if !slices.ContainsFunc(spec.Files, func(f core.File) bool { return f.Path == helper && slices.Contains(f.Voices, voice) }) {
			t.Errorf("%s does not download %s", voice, helper)
		}
	}
}

func TestOnlyClearlyLicensedVoicesAreCopied(t *testing.T) {
	spec, src := buildAll(t)
	use := map[string]string{}
	for _, v := range src.Voices {
		use[voiceID(v)] = v.Use
	}
	copied := 0
	for _, f := range spec.Files {
		if f.Mirror == "" {
			continue
		}
		copied++
		if use[f.Voices[0]] != "commercial-ok" {
			t.Errorf("%s must not be in our release", f.Path)
		}
	}
	if copied != 13*3 { // model, settings and model card
		t.Errorf("%d copied files", copied)
	}
}
