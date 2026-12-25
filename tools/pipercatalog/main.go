// Command pipercatalog writes catalog/piper.json from voices.json, which lists
// every voice of rhasspy/piper-voices at a pinned commit with its sizes,
// checksums, defaults and the licence line of its model card.
//
//	go run ./tools/pipercatalog
//
// "use" in voices.json is "commercial-ok" when the voice is on Piper's own
// reviewed list (docs/COMMERCIAL_USE.md in OHF-Voice/piper1-gpl), and
// "non-commercial" or "unknown" otherwise. "hide" marks voices that need a text
// front end the app does not have.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/tools/catalogfile"
)

const variant = "standard"

type source struct {
	Repo     string  `json:"repo"`
	Revision string  `json:"revision"`
	Voices   []voice `json:"voices"`
}

type voice struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	Lang         string   `json:"lang"`
	Language     string   `json:"language"`
	Country      string   `json:"country"`
	Quality      string   `json:"quality"`
	Rate         int      `json:"rate"`
	Gender       string   `json:"gender"`
	GenderSource string   `json:"genderSource"`
	Noise        float64  `json:"noise"`
	NoiseW       float64  `json:"noiseW"`
	Model        file     `json:"model"`
	Config       file     `json:"config"`
	Card         file     `json:"card"`
	Sample       string   `json:"sample"`
	Use          string   `json:"use"`
	Licence      string   `json:"licence"`
	Speakers     []string `json:"speakers"`
	Speaker      int      `json:"speaker"` // default
	Hide         string   `json:"hide"`
	Rank         int      `json:"rank"` // recommended voices, best first; 0 = not recommended
	HiFi         bool     `json:"hifi"` // trained on top of NVIDIA's Hi-Fi TTS data
}

// file is written as [path in the repository, bytes, sha256].
type file struct {
	Path   string
	Bytes  int64
	SHA256 string
}

func (f *file) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &[]any{&f.Path, &f.Bytes, &f.SHA256})
}

func main() {
	log.SetFlags(0)
	in := flag.String("in", "tools/pipercatalog/voices.json", "voice list")
	out := flag.String("out", "catalog/piper.json", "file to write")
	flag.Parse()
	if err := run(*in, *out); err != nil {
		log.Fatal(err)
	}
}

func run(in, out string) error {
	b, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	var src source
	if err := json.Unmarshal(b, &src); err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	spec, err := build(src)
	if err != nil {
		return err
	}
	text, err := catalogfile.Encode(spec)
	if err != nil {
		return err
	}
	return os.WriteFile(out, text, 0o644)
}

func build(src source) (core.ModelSpec, error) {
	voices := slices.DeleteFunc(src.Voices, func(v voice) bool { return v.Hide != "" })
	slices.SortStableFunc(voices, compareVoices)

	spec := describe()
	spec.Sources = map[string]core.Source{"hf": {Repo: src.Repo, Revision: src.Revision}}
	spec.Languages = languages(voices)
	hasDefault := map[string]bool{}
	for _, v := range voices {
		cv, err := convertVoice(v, src)
		if err != nil {
			return spec, err
		}
		lang := cv.Languages[0]
		cv.Default = !hasDefault[lang]
		hasDefault[lang] = true
		if sameName := func(o voice) bool {
			return o.Key != v.Key && o.Lang == v.Lang && o.Name == v.Name
		}; slices.ContainsFunc(voices, sameName) {
			cv.Name += " (" + cv.Quality + ")"
		}
		spec.Voices = append(spec.Voices, cv)
		spec.Files = append(spec.Files, files(v)...)
	}
	spec.Files = append(spec.Files, helpers(spec.Voices)...)
	return spec, nil
}

// compareVoices sorts by language, then puts the best first choice on top.
func compareVoices(a, b voice) int {
	if c := strings.Compare(languageName(a), languageName(b)); c != 0 {
		return c
	}
	score := func(v voice) int {
		s := 0
		if v.Rank == 0 {
			s = 100
		}
		s += v.Rank
		s += map[string]int{"commercial-ok": 0, "unknown": 40, "non-commercial": 60}[v.Use]
		s += map[string]int{"medium": 0, "high": 5, "low": 10, "x_low": 15}[v.Quality]
		if len(v.Speakers) > 1 {
			s += 3
		}
		return s
	}
	if c := score(a) - score(b); c != 0 {
		return c
	}
	return strings.Compare(a.Key, b.Key)
}

// hebrew is one real presenter's voice, and its data set has limits that go
// beyond personal use.
const hebrew = "he_IL-saspeech-medium"

// sorbian is published as Serbian, but its speakers read Lower and Upper Sorbian.
const sorbian = "sr_RS-serbski_institut-medium"

func languageCode(v voice) string {
	if v.Key == sorbian {
		return "wen"
	}
	return strings.ReplaceAll(v.Lang, "_", "-")
}

var countries = map[string]string{"Great Britain": "UK", "United States": "US"}

func languageName(v voice) string {
	switch v.Lang {
	case "en_GB", "en_US", "es_AR", "es_ES", "es_MX", "nl_BE", "nl_NL", "pt_BR", "pt_PT":
		country := v.Country
		if short, ok := countries[country]; ok {
			country = short
		}
		return v.Language + " (" + country + ")"
	}
	if v.Key == sorbian {
		return "Sorbian"
	}
	return v.Language
}

func languages(voices []voice) []core.Language {
	var out []core.Language
	for _, v := range voices {
		code := languageCode(v)
		if !slices.ContainsFunc(out, func(l core.Language) bool { return l.Code == code }) {
			out = append(out, core.Language{Code: code, Name: languageName(v)})
		}
	}
	return out
}

func voiceID(v voice) string { return strings.ReplaceAll(v.Key, "ã", "a") }

func convertVoice(v voice, src source) (core.Voice, error) {
	licence, err := licenceName(v)
	if err != nil {
		return core.Voice{}, err
	}
	out := core.Voice{
		ID:            voiceID(v),
		Name:          v.Name,
		Languages:     []string{languageCode(v)},
		Gender:        v.Gender,
		Description:   description(v),
		Quality:       map[string]string{"x_low": "lowest", "low": "low", "medium": "medium", "high": "high"}[v.Quality],
		Licence:       licence,
		LicenceURL:    hub(src, "blob", v.Card.Path),
		NonCommercial: v.Use == "non-commercial",
		LicenceUnsure: v.Use == "unknown",
		Featured:      v.Rank > 0,
		SampleRate:    v.Rate,
		Speakers:      speakers(v),
		Defaults:      map[string]float64{"noise_scale": v.Noise, "noise_w": v.NoiseW},
		SampleURL:     hub(src, "resolve", v.Sample),
	}
	if v.Key == hebrew {
		out.LicenceURL = "https://www.openslr.org/134/"
	}
	out.RTF, out.PeakMemoryMB = cost(v)
	return out, nil
}

func hub(src source, kind, file string) string {
	file = strings.ReplaceAll(file, "ã", "%C3%A3")
	return "https://huggingface.co/" + src.Repo + "/" + kind + "/" + src.Revision + "/" + file
}

// cost returns figures for voices that differ from the medium ones the variant
// describes: processor time per second of sound with one thread, and peak MB.
func cost(v voice) (rtf float64, memoryMB int) {
	switch {
	case v.Rate > 40000:
		return 0.25, 600
	case v.Quality == "high" && v.Model.Bytes > 100e6: // some "high" voices are medium-sized
		return 0.74, 450
	case v.Quality == "low":
		return 0.08, 0
	case v.Quality == "x_low":
		return 0.07, 0
	}
	return 0, 0
}

func description(v voice) string {
	var out []string
	switch {
	case v.Key == "de_DE-thorsten_emotional-medium":
		out = append(out, "One man in eight moods. Pick the mood under Speaker.")
	case v.Key == sorbian:
		out = append(out, "Two speakers: Lower Sorbian and Upper Sorbian.")
	case v.Key == hebrew:
		out = append(out, "The voice of presenter Shaul Amsterdamski. Not for commercial, broadcast or political use, and not to be used to harm him or the Israeli Public Broadcasting Corporation, or to suggest its support. English words are left out.")
	case v.Key == "en_GB-jenny_dioco-medium":
		out = append(out, "Please credit this voice as Jenny (Dioco).")
	case len(v.Speakers) > 1:
		out = append(out, fmt.Sprintf("%d speakers in one download.", len(v.Speakers)))
	}
	if rtf, _ := cost(v); rtf > 0.5 {
		out = append(out, "Takes about five times as long as a medium voice.")
	}
	if v.GenderSource == "estimated-from-pitch" {
		out = append(out, "Listed as "+v.Gender+" from the pitch of a sample; the maker does not say.")
	}
	return strings.Join(out, " ")
}

// speakers lists the default speaker first. Dataset codes get a plain number.
func speakers(v voice) []core.Speaker {
	named := map[string]bool{
		"de_DE-thorsten_emotional-medium": true, "en_GB-semaine-medium": true, "et_EE-news-medium": true,
		"fr_FR-upmc-medium": true, "is_IS-talromur-medium": true, "ku_TR-berfin_renas-medium": true,
		"uk_UA-ukrainian_tts-medium": true,
	}[v.Key]
	first := v.Speaker
	if v.Key == "de_DE-thorsten_emotional-medium" {
		first = slices.Index(v.Speakers, "neutral")
	}
	plain := map[string]string{"dsb": "Lower Sorbian", "hsb": "Upper Sorbian", "M": "Male", "F": "Female"}
	var out []core.Speaker
	for i, name := range v.Speakers {
		label := fmt.Sprintf("Speaker %d (%s)", i+1, name)
		if p := plain[name]; p != "" {
			label = p
		} else if named {
			label = strings.ToUpper(name[:1]) + name[1:]
		}
		s := core.Speaker{ID: i, Name: label}
		if i == first {
			out = slices.Insert(out, 0, s)
		} else {
			out = append(out, s)
		}
	}
	return out
}

// files keeps the model card with the voice: it is the only place that states
// the licence. Copies in our own release are limited to recommended voices that
// Piper lists as free for commercial use.
func files(v voice) []core.File {
	id := voiceID(v)
	mirrored := v.Rank > 0 && v.Use == "commercial-ok"
	var out []core.File
	for _, f := range []struct {
		file
		name string
	}{{v.Model, id + ".onnx"}, {v.Config, id + ".onnx.json"}, {v.Card, id + ".MODEL_CARD.md"}} {
		cf := core.File{Path: path.Join(id, f.name), Bytes: f.Bytes, SHA256: f.SHA256, Source: "hf", Remote: f.Path, Voices: []string{id}}
		if mirrored {
			cf.Mirror = "piper-" + f.name
		}
		out = append(out, cf)
	}
	return out
}

// helpers are the small models that add the vowels Arabic and Hebrew writing
// leaves out. Both are MIT and come from Piper's own repository.
func helpers(voices []core.Voice) []core.File {
	const base = "https://raw.githubusercontent.com/OHF-Voice/piper1-gpl/d38c23a6bfcd8f35341a01f44136883a622402bd/src/piper_tts/"
	out := []core.File{
		{Path: "vowels-ar/tashkeel.onnx", Bytes: 4788213, SHA256: "52c40d42ca094ff9ff07a091d0a1eafd7baa5cf2388e60a9cc89bacd8e5e955f", URLs: []string{base + "tashkeel/model.onnx"}},
		{Path: "vowels-he/nakdimon.onnx", Bytes: 21312753, SHA256: "9ff491dcc7d66392019d427a98b97d5de10c0d721628ae740858174ae22b190e", URLs: []string{base + "hebrew/nakdimon.onnx"}},
	}
	for i, language := range []string{"ar-JO", "he-IL"} {
		for _, v := range voices {
			if slices.Contains(v.Languages, language) {
				out[i].Voices = append(out[i].Voices, v.ID)
			}
		}
	}
	return out
}

var licencePatterns = []struct {
	match *regexp.Regexp
	name  string
}{
	{regexp.MustCompile(`(?i)by-nc-sa.?4\.0`), "CC BY-NC-SA 4.0"},
	{regexp.MustCompile(`(?i)by-nc.?4\.0`), "CC BY-NC 4.0"},
	{regexp.MustCompile(`(?i)lessac_blizzard2013`), "Blizzard 2013 research licence"},
	{regexp.MustCompile(`(?i)all rights reserved`), "All rights reserved"},
	{regexp.MustCompile(`(?i)CMU ARCTIC`), "Partly CMU ARCTIC, partly not stated"},
	{regexp.MustCompile(`(?i)iitm\.ac\.in`), "IIT Madras Indic TTS licence"},
	{regexp.MustCompile(`(?i)by-sa 3\.0 es`), "CC BY-SA 3.0 ES"},
	{regexp.MustCompile(`(?i)by-sa.?4\.0|Attribution-ShareAlike 4\.0`), "CC BY-SA 4.0"},
	{regexp.MustCompile(`(?i)by/3\.0`), "CC BY 3.0"},
	{regexp.MustCompile(`(?i)CC.BY.?4\.0|licenses/by/4\.0|Attribution 4\.0`), "CC BY 4.0"},
	{regexp.MustCompile(`(?i)^License: +CC-BY`), "CC BY"},
	{regexp.MustCompile(`(?i)CC0`), "CC0"},
	{regexp.MustCompile(`(?i)public domain`), "Public domain"},
	{regexp.MustCompile(`(?i)apache`), "Apache 2.0"},
	{regexp.MustCompile(`(?i)\bmit\b`), "MIT"},
	{regexp.MustCompile(`(?i)AGPLv3`), "AGPL 3.0"},
	{regexp.MustCompile(`(?i)GPL 2\.0`), "GPL 2.0"},
	{regexp.MustCompile(`(?i)unlicense\.org`), "Unlicense"},
	{regexp.MustCompile(`(?i)^(|License: +(See .*|Unknown|\*\*None.*))$`), "Not stated"},
}

func licenceName(v voice) (string, error) {
	if v.Key == "en_GB-jenny_dioco-medium" {
		return "Jenny (Dioco) licence", nil
	}
	if v.Key == hebrew {
		return "SASPEECH, non-commercial", nil
	}
	for _, p := range licencePatterns {
		if p.match.MatchString(v.Licence) {
			return p.name, nil
		}
	}
	return "", fmt.Errorf("%s: no name for licence line %q", v.Key, v.Licence)
}
