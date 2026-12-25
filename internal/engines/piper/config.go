package piper

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode/utf8"
)

// The kinds of phonemes that voices of this package can be trained on.
const (
	kindEspeak = "espeak"
	kindText   = "text" // plain letters
	kindHebrew = "hebrew"
)

// config is the .onnx.json file of a voice.
type config struct {
	Audio struct {
		SampleRate int `json:"sample_rate"`
	} `json:"audio"`
	Espeak struct {
		Voice string `json:"voice"`
	} `json:"espeak"`
	Inference struct {
		NoiseScale  float64 `json:"noise_scale"`
		LengthScale float64 `json:"length_scale"`
		NoiseW      float64 `json:"noise_w"`
	} `json:"inference"`
	PhonemeType   string             `json:"phoneme_type"`
	PhonemeIDs    map[string][]int64 `json:"phoneme_id_map"`
	PhonemeCounts map[string]int64   `json:"phoneme_counts"` // how often each was in the training data; often missing
	VowelClusters [][]string         `json:"vowel_clusters"`
	Speakers      int                `json:"num_speakers"`

	clusters []string // the usable VowelClusters, such as "aɪ"
}

func readConfig(path string) (*config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c, err := parseConfig(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func parseConfig(b []byte) (*config, error) {
	c := &config{PhonemeType: kindEspeak, Speakers: 1} // older files leave these out
	c.Inference.NoiseScale, c.Inference.LengthScale, c.Inference.NoiseW = 0.667, 1, 0.8
	if err := json.Unmarshal(b, c); err != nil {
		return nil, err
	}
	for _, parts := range c.VowelClusters {
		cluster := strings.Join(parts, "")
		if _, ok := c.PhonemeIDs[cluster]; ok {
			c.clusters = append(c.clusters, cluster)
		}
	}
	slices.SortFunc(c.clusters, func(a, b string) int { return len(b) - len(a) })
	return c, c.check()
}

func (c *config) check() error {
	if r := c.Audio.SampleRate; r < 8000 || r > 192000 {
		return fmt.Errorf("sample rate %d", r)
	}
	if c.Inference.LengthScale <= 0 {
		return fmt.Errorf("length scale %v", c.Inference.LengthScale)
	}
	for _, p := range []string{symbolStart, symbolPad, symbolEnd} {
		if len(c.PhonemeIDs[p]) == 0 {
			return fmt.Errorf("no id for %q", p)
		}
	}
	if c.PhonemeType == kindEspeak && c.Espeak.Voice == "" {
		return errors.New("no espeak voice")
	}
	return nil
}

// Symbols of the phoneme_id_map that are not sounds.
const (
	symbolPad   = "_"
	symbolStart = "^"
	symbolEnd   = "$"
)

// trained tells whether a mark was in the training data, as far as known.
func (c *config) trained(mark rune) bool { return c.PhonemeCounts[string(mark)] > 0 }

// marks replaces the marks in phonemes by those that the voice learned. Piper
// drops wide marks such as 。 so a voice knows a full stop there only if somebody
// prepared the training text. Hebrew voices were trained without any marks.
func (c *config) marks(phonemes string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '。':
			r = '.'
		case '？':
			r = '?'
		case '！':
			r = '!'
		case '，':
			r = ','
		case '.', '?', '!', ',', ':', ';':
			if c.PhonemeType != kindHebrew {
				return r
			}
		default:
			return r
		}
		if c.trained(r) {
			return r
		}
		return -1
	}, phonemes)
}

// ids turns phonemes into the numbers for the model, and returns the phonemes
// that the voice does not have.
func (c *config) ids(phonemes string) (ids []int64, missing []string) {
	pad := c.PhonemeIDs[symbolPad]
	ids = append(append(ids, c.PhonemeIDs[symbolStart]...), pad...)
	for phonemes != "" {
		symbol := c.next(phonemes)
		phonemes = phonemes[len(symbol):]
		if id, ok := c.PhonemeIDs[symbol]; ok {
			ids = append(append(ids, id...), pad...)
		} else {
			missing = append(missing, symbol)
		}
	}
	return append(ids, c.PhonemeIDs[symbolEnd]...), missing
}

// next returns the first symbol of phonemes: the longest vowel cluster if the
// voice was trained with those, or one character.
func (c *config) next(phonemes string) string {
	for _, cluster := range c.clusters {
		if strings.HasPrefix(phonemes, cluster) {
			return cluster
		}
	}
	_, size := utf8.DecodeRuneInString(phonemes)
	return phonemes[:size]
}
