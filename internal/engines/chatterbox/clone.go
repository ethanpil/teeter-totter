package chatterbox

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/ort"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

const (
	leastSeconds  = 5.0 // the makers refuse anything shorter
	usualLoudness = -27 // LUFS
	longest       = 10 * time.Minute
)

// recording is how a recording is prepared for the encoder.
type recording struct {
	seconds float64 // the most to use, from the start
	level   bool    // bring it to the loudness that the makers use
}

// cloner turns recordings into voices.
type cloner struct{ enginekit.Recordings[voice] }

func newCloner(o core.LoadOptions) cloner {
	return cloner{enginekit.Recordings[voice]{Options: o, Name: "chatterbox-v1", Encode: encode, Parse: parseVoice}}
}

func (c *cloner) voice(ctx context.Context, clone *core.Clone, r recording) (v voice, note string, err error) {
	pcm, err := load(clone.WAV, r)
	if err != nil {
		return v, "", err
	}
	return c.Voice(ctx, clone, pcm)
}

func load(file string, r recording) ([]float32, error) {
	clip, err := sound.Load(file, longest)
	if err != nil {
		return nil, err
	}
	pcm := clip.PCM
	if clip.SampleRate != sampleRate {
		pcm = sound.Resample(pcm, clip.SampleRate, sampleRate)
	}
	if r.level {
		even(pcm)
	}
	pcm = pcm[:min(len(pcm), int(r.seconds*sampleRate))]
	if len(pcm) <= leastSeconds*sampleRate {
		return nil, core.Userf(nil, "This model needs a recording of more than 5 seconds. Make the voice again with 10 to 15 seconds of speech.")
	}
	if sound.Peak(pcm) == 0 {
		return nil, core.Userf(nil, "The recording of this voice begins with a long silence. Cut that off, and make the voice again.")
	}
	return pcm, nil
}

// even brings a recording to the usual loudness.
func even(pcm []float32) {
	gain := sound.Amplitude(usualLoudness - sound.Loudness(pcm, sampleRate))
	if math.IsInf(gain, 0) || math.IsNaN(gain) {
		return // too quiet to be measured
	}
	for i := range pcm {
		pcm[i] *= float32(gain)
	}
}

func encode(ctx context.Context, encoder *ort.Session, pcm []float32) ([]byte, error) {
	audio, err := ort.Tensor(pcm, 1, int64(len(pcm)))
	if err != nil {
		return nil, err
	}
	defer ort.Free(audio)
	r, err := encoder.RunNamed(ctx, map[string]ort.Value{"audio_values": audio})
	if err != nil {
		return nil, err
	}
	defer r.Free()
	v, err := readVoice(r)
	if err != nil {
		return nil, err
	}
	return v.bytes(), nil
}

func readVoice(r ort.Results) (v voice, err error) {
	for _, out := range []struct {
		name string
		to   *[]float32
	}{{"audio_features", &v.style}, {"speaker_embeddings", &v.speaker}, {"speaker_features", &v.sound}} {
		data, err := r.Floats(out.name)
		if err != nil {
			return v, err
		}
		*out.to = append([]float32(nil), data...)
	}
	tokens, ok := r["audio_tokens"]
	if !ok {
		return v, errors.New("chatterbox: the encoder made no speech")
	}
	speech, err := ort.Data[int64](tokens)
	v.speech = append([]int64(nil), speech...)
	if err != nil {
		return v, err
	}
	v.even()
	return v, v.check()
}
