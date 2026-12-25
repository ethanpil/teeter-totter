package pocket

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"slices"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/ort"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

// Sliding over the recording keeps the memory of the encoder small: it needs
// 5 GB for 30 seconds at once. Its result for a frame depends on fewer than
// leadFrames before it, so nothing changes.
const (
	blockFrames = 25
	leadFrames  = 38
)

// recording is how a recording is prepared for the encoder.
type recording struct {
	seconds float64 // the most to use
	tidyEnd bool    // end after the last word, with a short silence
}

// cloner turns recordings into voices.
type cloner struct {
	enginekit.Recordings[embedding]
	bundle *bundle
}

func newCloner(o core.LoadOptions, b *bundle) *cloner {
	c := &cloner{bundle: b}
	c.Recordings = enginekit.Recordings[embedding]{
		Options: o, Name: "pocket-v1", Encode: c.encode,
		Parse: func(stored []byte) (embedding, error) { return parseVoice(stored, b.Width) },
	}
	return c
}

func (c *cloner) voice(ctx context.Context, clone *core.Clone, r recording) (v embedding, note string, err error) {
	pcm, err := c.load(clone.WAV, r)
	if err != nil {
		return v, "", err
	}
	return c.Voice(ctx, clone, pcm)
}

// load reads a recording and prepares it: not too long, ending on a pause, and
// a whole number of frames.
func (c *cloner) load(file string, r recording) ([]float32, error) {
	pcm, err := readWAV(file, c.bundle.SampleRate)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, core.Userf(err, "The recording of this voice is missing. Make the voice again.")
		}
		return nil, core.Userf(err, "The recording of this voice could not be read. Make the voice again.")
	}
	pcm = shorten(pcm, c.bundle.SampleRate, r.seconds)
	if r.tidyEnd {
		pcm = endOnPause(pcm, c.bundle.SampleRate)
	}
	if len(pcm) == 0 {
		return nil, core.Userf(nil, "The recording of this voice is empty. Make the voice again.")
	}
	frame := c.bundle.SamplesPerFrame
	return append(slices.Clip(pcm), make([]float32, (frame-len(pcm)%frame)%frame)...), nil
}

func readWAV(file string, rate int) (pcm []float32, err error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	w, err := sound.NewWAVReader(f)
	if err != nil {
		return nil, err
	}
	if w.SampleRate != rate {
		return nil, fmt.Errorf("%d samples a second, want %d", w.SampleRate, rate)
	}
	buf := make([]float32, rate)
	for {
		n, err := w.Read(buf)
		pcm = append(pcm, buf[:n]...)
		if err == io.EOF {
			return pcm, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// loudness returns the level of every stretch of size samples.
func loudness(pcm []float32, size int) []float64 {
	var out []float64
	for piece := range slices.Chunk(pcm, size) {
		out = append(out, sound.RMS(piece))
	}
	return out
}

// shorten cuts a recording that is longer than wanted, in the quietest place of
// the last two seconds, so that no word is cut in half.
func shorten(pcm []float32, rate int, seconds float64) []float32 {
	const search, pause = 2, 10 // seconds, and stretches of 20 ms
	most := int(seconds * float64(rate))
	if len(pcm) <= most {
		return pcm
	}
	size := rate / 50
	from := max(0, most-search*rate)
	levels := loudness(pcm[from:most], size)
	best, quietest := len(levels), math.Inf(1)
	for i := 0; i+pause <= len(levels); i++ {
		sum := 0.0
		for _, l := range levels[i : i+pause] {
			sum += l * l
		}
		if sum <= quietest {
			best, quietest = i+pause/2, sum
		}
	}
	return pcm[:min(most, from+best*size)]
}

// endOnPause drops what follows the last loud sound, fades out, and adds a short
// silence. The makers do the same, because a voice that ends within a word makes
// noise at the start of every sentence.
func endOnPause(pcm []float32, rate int) []float32 {
	const quieter = 0.0177827941 // 35 dB
	size := rate / 50
	if len(pcm) < size {
		return pcm
	}
	levels := loudness(pcm, size)
	loudest, last := 0.0, 0
	for _, l := range levels {
		loudest = max(loudest, l)
	}
	for i, l := range levels {
		if l > loudest*quieter {
			last = i
		}
	}
	end := min((last+1)*size, len(pcm))
	out := append(make([]float32, 0, end+4*size), pcm[:end]...)
	for i := range size {
		out[end-size+i] *= float32(1 - float64(i)/float64(size-1))
	}
	return append(out, make([]float32, 4*size)...)
}

func (c *cloner) encode(ctx context.Context, encoder *ort.Session, pcm []float32) ([]byte, error) {
	v := embedding{width: c.bundle.Width}
	samples := c.bundle.SamplesPerFrame
	total := len(pcm) / samples
	for from := 0; from < total; from += blockFrames {
		to, lead := min(total, from+blockFrames), min(from, leadFrames)
		block, err := encodeBlock(ctx, encoder, pcm[(from-lead)*samples:to*samples])
		if err != nil {
			return nil, err
		}
		if len(block) != (to-from+lead)*v.width {
			return nil, fmt.Errorf("pocket: the encoder made %d numbers of %d frames", len(block), to-from+lead)
		}
		v.data = append(v.data, block[lead*v.width:]...)
	}
	return v.bytes(), nil
}

func encodeBlock(ctx context.Context, encoder *ort.Session, pcm []float32) ([]float32, error) {
	audio, err := ort.Tensor(pcm, 1, 1, int64(len(pcm)))
	if err != nil {
		return nil, err
	}
	defer ort.Free(audio)
	r, err := encoder.RunNamed(ctx, map[string]ort.Value{"audio": audio})
	if err != nil {
		return nil, err
	}
	defer r.Free()
	data, err := r.Floats("embeddings")
	return append([]float32(nil), data...), err
}
