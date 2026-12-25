package voices

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/ethanpil/teeter-totter/internal/sound"
	"github.com/ethanpil/teeter-totter/internal/store"
)

const (
	modelRate = 24000
	evenLevel = -20.0 // LUFS
	mostPeak  = -1.0  // dBFS
)

// forModels returns the part of a recording that the models get.
func forModels(c sound.Clip, h heard, level bool) sound.Clip {
	pcm := sound.Resample(c.PCM[h.from:h.to], c.SampleRate, modelRate)
	if level {
		pcm = evenOut(pcm, modelRate)
	}
	return sound.Clip{PCM: pcm, SampleRate: modelRate}
}

// evenOut changes the volume to evenLevel. A quiet recording stays below that
// where single peaks would otherwise be cut off.
func evenOut(pcm []float32, rate int) []float32 {
	now := sound.Loudness(pcm, rate)
	if now == sound.Silence {
		return pcm
	}
	room := sound.Amplitude(mostPeak) / float64(sound.Peak(pcm))
	gain := min(sound.Amplitude(evenLevel-now), max(1, room))
	out := make([]float32, len(pcm))
	for i, v := range pcm {
		out[i] = float32(float64(v) * gain)
	}
	return out
}

// saveWAV writes a whole file or none.
func saveWAV(path string, c sound.Clip) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	w, err := sound.NewWAVWriter(f, c.SampleRate)
	if err == nil {
		err = errors.Join(w.WriteFloat32(c.PCM), w.Close())
	}
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = store.Rename(f.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}
