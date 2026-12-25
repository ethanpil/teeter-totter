package piper

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/engines/piper/arabic"
	"github.com/ethanpil/teeter-totter/internal/engines/piper/hebrew"
	"github.com/ethanpil/teeter-totter/internal/ort"
)

// voice is one loaded voice.
type voice struct {
	id       string
	config   *config
	model    *ort.Session
	frontend frontend
	notes    []string // shown with every section
}

// voiceFiles are the absolute paths of a voice's files.
type voiceFiles struct {
	model, config string
	helper        string // model that adds vowels to the text; "" when the voice has none
}

const configSuffix = ".json" // after the whole name of the model file

// findFiles looks for the files of a voice in the model description. The voice
// itself is the .onnx file with a .onnx.json beside it. Any other .onnx file that
// the voice needs is its helper.
func findFiles(o core.LoadOptions, id string) (voiceFiles, error) {
	choice := o.Choice
	choice.Voice = id
	var paths []string
	for _, f := range o.Spec.Needed(choice) {
		paths = append(paths, f.Path)
	}
	var files voiceFiles
	find := func(into *string, path string) error {
		if *into != "" {
			return fmt.Errorf("piper: voice %s has two files for the same purpose, one is %s", id, path)
		}
		var err error
		*into, err = o.File(path)
		return err
	}
	for _, p := range paths {
		if !strings.HasSuffix(p, ".onnx") {
			continue
		}
		var err error
		if slices.Contains(paths, p+configSuffix) {
			err = errors.Join(find(&files.model, p), find(&files.config, p+configSuffix))
		} else {
			err = find(&files.helper, p)
		}
		if err != nil {
			return voiceFiles{}, err
		}
	}
	if files.model == "" {
		return voiceFiles{}, core.Userf(nil, "Piper has no voice called %q. Choose another voice.", id)
	}
	return files, nil
}

func openVoice(ctx context.Context, o core.LoadOptions, id string) (*voice, error) {
	files, err := findFiles(o, id)
	if err != nil {
		return nil, err
	}
	c, err := readConfig(files.config)
	if err != nil {
		return nil, damaged(err)
	}
	if err := ort.Init(""); err != nil {
		return nil, err
	}
	v := &voice{id: id, config: c}
	if err := v.openFrontend(ctx, o, files.helper); err != nil {
		return nil, err
	}
	if v.model, err = ort.Open(files.model, ort.Options{Threads: o.Threads, Outputs: []string{"output"}}); err != nil {
		return nil, errors.Join(damaged(err), v.frontend.Close())
	}
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(err, v.Close())
	}
	return v, nil
}

func damaged(err error) error {
	return core.Userf(err, "The files of this voice could not be read. Remove the voice and download it again.")
}

func (v *voice) openFrontend(ctx context.Context, o core.LoadOptions, helper string) error {
	switch v.config.PhonemeType {
	case kindText:
		v.frontend = textFrontend{}
		return nil
	case kindHebrew:
		if helper == "" {
			return fmt.Errorf("piper: %s does not list the model that adds Hebrew vowels", v.id)
		}
		f, err := hebrew.Open(ctx, helper, o.Threads)
		if err != nil {
			return damaged(err)
		}
		v.frontend = hebrewFrontend{f}
		return nil
	case kindEspeak:
		return v.openEspeak(o, helper)
	}
	return core.Userf(fmt.Errorf("phoneme_type %q", v.config.PhonemeType),
		"This voice needs a newer version of Teeter Totter. Choose another voice.")
}

func (v *voice) openEspeak(o core.LoadOptions, helper string) error {
	if err := enginekit.StartEspeak(o.DataDir); err != nil {
		return err
	}
	f := espeakFrontend{voice: v.config.Espeak.Voice}
	if f.voice == "ar" {
		if helper == "" {
			v.notes = append(v.notes, "The vowel marks were not added, because the model for that is not installed.")
		} else {
			var err error
			if f.vowels, err = arabic.Open(helper, o.Threads); err != nil {
				return damaged(err)
			}
		}
	}
	v.frontend = f
	return nil
}

func (v *voice) Close() error { return errors.Join(v.model.Close(), v.frontend.Close()) }

// spans replaces typed IPA that the voice cannot use by the written word, and
// tidies the rest.
func (v *voice) spans(in []core.Span) []core.Span {
	var out []core.Span
	for _, s := range in {
		if s.IPA != "" {
			if s.IPA = v.ipa(s.IPA); s.IPA == "" {
				s = core.Span{Text: s.Word}
			}
		}
		if n := len(out); s.Text != "" && n > 0 && out[n-1].Text != "" {
			out[n-1].Text += s.Text
		} else {
			out = append(out, s)
		}
	}
	return out
}

// Letters in typed IPA that Piper voices know as two.
var singleLetters = strings.NewReplacer("ʤ", "dʒ", "ʧ", "tʃ", "ʦ", "ts", "ʣ", "dz", "ʥ", "dʑ", "ʨ", "tɕ")

// ipa returns typed IPA in the voice's symbols, or "" when there is nothing that
// the voice can say.
func (v *voice) ipa(typed string) string {
	if v.config.PhonemeType == kindText {
		return ""
	}
	s := singleLetters.Replace(norm.NFD.String(enginekit.CleanIPA(typed)))
	if strings.HasPrefix(v.config.Espeak.Voice, "en") {
		// English dictionaries write /r/ for the sound that is ɹ in IPA. English
		// voices never heard the rolled r.
		s = strings.ReplaceAll(s, "r", "ɹ")
	}
	known := strings.ContainsFunc(s, func(r rune) bool {
		_, ok := v.config.PhonemeIDs[string(r)]
		return ok && hasLetter(string(r))
	})
	if !known {
		return ""
	}
	return s
}

// style holds the settings of a section, in the model's terms.
type style struct {
	noise, length, noiseW float32
	speaker               int64
	normalize             bool
	volume                float32
}

// maxNoiseW is the limit for the variation of timing. Above it the length runs
// away: 3.0 made 82 seconds out of a 3 second sentence.
const maxNoiseW = 1.2

const minSpeed = 0.1

func (v *voice) style(in core.Input) (style, error) {
	inference := v.config.Inference
	s := style{
		noise:     float32(max(0, in.Setting("noise_scale", inference.NoiseScale))),
		length:    float32(inference.LengthScale / max(minSpeed, in.Setting("speed", 1))),
		noiseW:    float32(min(maxNoiseW, max(0, in.Setting("noise_w", inference.NoiseW)))),
		normalize: in.Setting("normalize", 1) != 0,
		volume:    float32(in.Setting("volume", 1)),
	}
	if v.config.Speakers > 1 {
		// The model takes a negative number and wraps it around.
		if in.Speaker < 0 || in.Speaker >= v.config.Speakers {
			return s, core.Userf(nil, "The voice %s has no speaker number %d. Choose another speaker.", v.id, in.Speaker)
		}
		s.speaker = int64(in.Speaker)
	}
	return s, nil
}

// say makes the sound of one sentence and passes it to emit.
func (v *voice) say(ctx context.Context, ids []int64, s style, emit func([]float32) error) error {
	n := int64(len(ids))
	input, err1 := ort.Tensor(ids, 1, n)
	length, err2 := ort.Tensor([]int64{n}, 1)
	scales, err3 := ort.Tensor([]float32{s.noise, s.length, s.noiseW}, 3)
	speaker, err4 := ort.Tensor([]int64{s.speaker}, 1)
	defer ort.Free(input, length, scales, speaker)
	if err := errors.Join(err1, err2, err3, err4); err != nil {
		return err
	}
	inputs := map[string]ort.Value{"input": input, "input_lengths": length, "scales": scales}
	if v.config.Speakers > 1 { // the others do not have this input
		inputs["sid"] = speaker
	}
	out, err := v.model.RunNamed(ctx, inputs)
	if err != nil {
		return err
	}
	defer out.Free()
	pcm, err := out.Floats("output")
	if err != nil {
		return err
	}
	s.level(pcm)
	return emit(pcm)
}

// silent is the peak below which a sentence counts as silence.
const silent = 1e-8

// level sets the volume. Like Piper, it brings every sentence to the same peak
// first, unless that is turned off.
func (s style) level(pcm []float32) {
	gain := s.volume
	if s.normalize {
		var peak float32
		for _, x := range pcm {
			peak = max(peak, float32(math.Abs(float64(x))))
		}
		if peak < silent {
			clear(pcm)
			return
		}
		gain /= peak
	}
	for i, x := range pcm {
		pcm[i] = min(1, max(-1, x*gain))
	}
}
