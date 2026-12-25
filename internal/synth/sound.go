package synth

import (
	"errors"
	"io"
	"os"

	"github.com/ethanpil/teeter-totter/internal/lame"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

type encoder interface {
	WriteFloat32(pcm []float32) error
	Close() error
}

// soundFile is a WAV or MP3 file being written.
type soundFile struct {
	path    string
	rate    int
	samples int64
	size    int64 // bytes in the file up to the last sample

	file *os.File
	enc  encoder
}

func createWAV(path string, rate int) (*soundFile, error) {
	return create(path, rate, func(f *os.File) (encoder, error) { return sound.NewWAVWriter(f, rate) })
}

func createMP3(path string, rate, bitrate int, tags lame.Tags) (*soundFile, error) {
	return create(path, rate, func(f *os.File) (encoder, error) {
		return lame.NewWriter(f, lame.Options{SampleRate: rate, Bitrate: bitrate, Tags: tags})
	})
}

func create(path string, rate int, start func(*os.File) (encoder, error)) (*soundFile, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	enc, err := start(f)
	if err != nil {
		return nil, errors.Join(err, f.Close(), os.Remove(path))
	}
	s := &soundFile{path: path, rate: rate, file: f, enc: enc}
	if s.size, err = f.Seek(0, io.SeekCurrent); err != nil {
		return nil, errors.Join(err, s.close(), os.Remove(path))
	}
	return s, nil
}

func (s *soundFile) seconds() float64 { return float64(s.samples) / float64(s.rate) }

// write appends all of pcm or, when it fails, nothing.
func (s *soundFile) write(pcm []float32) error {
	if err := s.enc.WriteFloat32(pcm); err != nil {
		return errors.Join(err, s.file.Truncate(s.size))
	}
	s.samples += int64(len(pcm))
	var err error
	s.size, err = s.file.Seek(0, io.SeekCurrent)
	return err
}

func (s *soundFile) silence(seconds float64) error {
	var zeros [4096]float32
	for left := samplesIn(seconds, s.rate); left > 0; {
		n := min(left, len(zeros))
		if err := s.write(zeros[:n]); err != nil {
			return err
		}
		left -= n
	}
	return nil
}

func samplesIn(seconds float64, rate int) int { return int(seconds*float64(rate) + 0.5) }

// close completes the file and makes sure that it is on the disk. Without an
// error the file is good, even if a write failed before.
func (s *soundFile) close() error {
	err := s.enc.Close()
	if err == nil {
		err = s.file.Sync()
	}
	return errors.Join(err, s.file.Close())
}

// writeWAV saves one section.
func writeWAV(path string, rate int, pcm []float32) error {
	f, err := createWAV(path, rate)
	if err != nil {
		return err
	}
	if err := errors.Join(f.write(pcm), f.close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

// readError is a problem with the file that sound is copied from.
type readError struct{ error }

func (e readError) Unwrap() error { return e.error }

// appendWAV copies a kept section into s.
func (s *soundFile) appendWAV(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return readError{err}
	}
	defer f.Close()
	in, err := sound.NewWAVReader(f)
	if err != nil {
		return readError{err}
	}
	buf := make([]float32, 1<<15)
	for {
		n, err := in.Read(buf)
		if err := s.write(buf[:n]); err != nil {
			return err
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return readError{err}
		}
	}
}
