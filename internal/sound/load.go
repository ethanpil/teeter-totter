//go:build cgo

package sound

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// Clip is mono sound in memory.
type Clip struct {
	PCM        []float32
	SampleRate int
}

// Seconds returns how long the clip lasts.
func (c Clip) Seconds() float64 {
	if c.SampleRate == 0 {
		return 0
	}
	return float64(len(c.PCM)) / float64(c.SampleRate)
}

var errTooLong = errors.New("the recording is too long")

// Load reads a WAV or MP3 recording that someone chose, mixed to mono at its own
// sample rate. Longer ones than limit are refused. Errors are core.UserError.
func Load(path string, limit time.Duration) (Clip, error) {
	clip, err := load(path, limit.Seconds())
	var known *core.UserError
	switch {
	case err == nil && Peak(clip.PCM) == 0:
		return Clip{}, core.Userf(nil, "There is no sound in this recording.")
	case err == nil:
		return clip, nil
	case errors.As(err, &known):
		return Clip{}, err
	case errors.Is(err, errTooLong):
		return Clip{}, core.Userf(err, "This recording is too long. Choose one of %s or less.", inWords(limit))
	case errors.Is(err, os.ErrNotExist):
		return Clip{}, core.Userf(err, "This recording can no longer be found. It may have been moved or deleted.")
	}
	return Clip{}, core.Userf(err, "This recording could not be read. Try saving it again as a WAV file.")
}

func inWords(d time.Duration) string {
	if d < 2*time.Minute {
		return fmt.Sprintf("%.0f seconds", d.Seconds())
	}
	return fmt.Sprintf("%.0f minutes", d.Minutes())
}

func load(path string, limit float64) (Clip, error) {
	f, err := os.Open(path)
	if err != nil {
		return Clip{}, err
	}
	defer f.Close()
	head := make([]byte, 12)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return Clip{}, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return Clip{}, err
	}
	switch kind(head[:n]) {
	case "wav":
		return readWAV(f, limit)
	case "mp3":
		// The best MP3 quality is 40 kB per second; the rest is room for pictures.
		most := int64(limit*40_000) + 32<<20
		b, err := io.ReadAll(io.LimitReader(f, most+1))
		if err != nil {
			return Clip{}, err
		}
		if int64(len(b)) > most {
			return Clip{}, errTooLong
		}
		return decodeMP3(b, limit)
	}
	return Clip{}, core.Userf(fmt.Errorf("file starts with % x", head[:n]), "This file is not a WAV or MP3 recording. Save it in one of those formats and try again.")
}

// kind recognises a file by its first bytes, because names can be wrong.
func kind(head []byte) string {
	switch {
	case len(head) == 12 && bytes.HasPrefix(head, []byte("RIFF")) && bytes.HasSuffix(head, []byte("WAVE")):
		return "wav"
	case bytes.HasPrefix(head, []byte("ID3")):
		return "mp3"
	case len(head) >= 2 && head[0] == 0xFF && head[1]&0xE6 == 0xE2: // frame sync, layer 3
		return "mp3"
	}
	return ""
}

func readWAV(r io.Reader, limit float64) (Clip, error) {
	w, err := NewWAVReader(r)
	if err != nil {
		return Clip{}, err
	}
	clip := Clip{SampleRate: w.SampleRate}
	buf := make([]float32, 1<<14)
	for {
		n, err := w.Read(buf)
		clip.PCM = append(clip.PCM, buf[:n]...)
		if err == io.EOF {
			return clip, nil
		}
		if err != nil {
			return Clip{}, err
		}
		if clip.Seconds() > limit {
			return Clip{}, errTooLong
		}
	}
}
