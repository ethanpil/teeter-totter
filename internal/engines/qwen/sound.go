package qwen

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/ethanpil/teeter-totter/internal/ort"
)

const (
	sampleRate   = 24000
	frameSamples = 1920 // a frame is 80 ms
)

// decoding says how speech is divided for the decoder, in frames.
type decoding struct {
	block  int // decoded at once
	before int // that the decoder hears again before each block, so that the blocks fit together
}

// decode turns speech into sound, block by block.
func decode(ctx context.Context, decoder *ort.Session, speech []frame, d decoding, emit func([]float32) error) error {
	for from := 0; from < len(speech); from += d.block {
		before := min(d.before, from)
		pcm, err := decodeBlock(ctx, decoder, speech[from-before:min(from+d.block, len(speech))])
		if err != nil {
			return err
		}
		if err := emit(pcm[before*frameSamples:]); err != nil {
			return err
		}
	}
	return nil
}

func decodeBlock(ctx context.Context, decoder *ort.Session, speech []frame) ([]float32, error) {
	n := len(speech)
	codes := make([]int64, len(frame{})*n)
	for t, f := range speech {
		for i, id := range f {
			codes[i*n+t] = id
		}
	}
	in, err := ort.Tensor(codes, 1, int64(len(frame{})), int64(n))
	if err != nil {
		return nil, err
	}
	defer ort.Free(in)
	pcm := make([]float32, n*frameSamples)
	out, err := ort.Tensor(pcm, 1, 1, int64(len(pcm)))
	if err != nil {
		return nil, err
	}
	defer ort.Free(out)
	if err := decoder.Run(ctx, []ort.Value{in}, []ort.Value{out}); err != nil {
		return nil, fmt.Errorf("decoding %d frames: %w", n, err)
	}
	for _, x := range pcm {
		if math.IsNaN(float64(x)) {
			return nil, errors.New("the decoder made something that is not sound")
		}
	}
	return pcm, nil
}
