package kitten

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/styletts"
)

const (
	maxVoices     = 100
	maxVoiceBytes = 4 << 20
)

// readVoices reads an .npz file of NumPy: a ZIP archive with one table per voice.
func readVoices(file string) (map[string]styletts.Voice, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	if len(z.File) > maxVoices {
		return nil, fmt.Errorf("%d voices are too many", len(z.File))
	}
	voices := map[string]styletts.Voice{}
	for _, f := range z.File {
		voice, err := readVoice(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		voices[strings.TrimSuffix(f.Name, ".npy")] = voice
	}
	return voices, nil
}

func readVoice(f *zip.File) (voice styletts.Voice, err error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, r.Close()) }()
	b, err := io.ReadAll(io.LimitReader(r, maxVoiceBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxVoiceBytes {
		return nil, errors.New("the file is too large")
	}
	numbers, err := npyData(b)
	if err != nil {
		return nil, err
	}
	return styletts.ParseVoice(numbers)
}

// npyData checks the header of a .npy file and returns what follows it. The
// header is a line of Python after a magic number, the version and its length.
func npyData(b []byte) ([]byte, error) {
	const fixed = 10
	if len(b) < fixed || !bytes.HasPrefix(b, []byte("\x93NUMPY\x01")) {
		return nil, errors.New("not a NumPy file of version 1")
	}
	size := fixed + int(binary.LittleEndian.Uint16(b[8:]))
	if len(b) < size {
		return nil, errors.New("the file ends in its header")
	}
	header := strings.ReplaceAll(string(b[fixed:size]), " ", "")
	if !strings.Contains(header, "'descr':'<f4'") || !strings.Contains(header, "'fortran_order':False") {
		return nil, fmt.Errorf("unexpected number format: %s", strings.TrimSpace(header))
	}
	return b[size:], nil
}
