package enginekit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/ort"
	"github.com/ethanpil/teeter-totter/internal/store"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
)

// Recordings turns recordings into voices with the encoder of a model. The result
// is kept beside the recording. A model has another encoder, and so another file,
// for every language or version that needs one.
type Recordings[Voice any] struct {
	Options core.LoadOptions
	// Name stands in the names of the files. It must change when recordings are
	// prepared, encoded or stored differently: "pocket-v1".
	Name string
	// Encode returns the voice as it is stored. The encoder is loaded for this only.
	Encode func(ctx context.Context, encoder *ort.Session, pcm []float32) ([]byte, error)
	Parse  func(stored []byte) (Voice, error)
}

// Voice returns the voice of a prepared recording. A result that cannot be kept is
// no reason to stop: the note says so.
func (r *Recordings[Voice]) Voice(ctx context.Context, clone *core.Clone, pcm []float32) (v Voice, note string, err error) {
	encoder := r.encoder()
	if encoder == nil {
		return v, "", core.Userf(nil, "%s cannot copy voices in this version. Choose one of its ready-made voices.", r.Options.Spec.Name)
	}
	key := recordingKey(r.Name, encoder.SHA256, pcm)
	file := filepath.Join(clone.CacheDir, fmt.Sprintf("%s-%.16s.bin", r.Name, encoder.SHA256))
	if stored, err := readKept(file, key); err == nil { // a missing, old or damaged file is simply made again
		if v, err := r.Parse(stored); err == nil {
			return v, "", nil
		}
	}
	stored, err := r.encode(ctx, encoder.Path, pcm)
	if err != nil {
		return v, "", err
	}
	// It is read back at once, so that a seed gives the same result the next time.
	if v, err = r.Parse(stored); err != nil {
		return v, "", fmt.Errorf("the encoder of %s: %w", r.Options.Spec.ID, err)
	}
	if err := keep(file, key, stored); err != nil {
		note = fmt.Sprintf("The prepared voice could not be kept, so it will be prepared again next time: %v", err)
	}
	return v, note, nil
}

// encoder returns the file that only cloned voices need.
func (r *Recordings[Voice]) encoder() *core.File {
	choice := r.Options.Choice
	choice.Cloning, choice.Voice = true, ""
	for _, f := range r.Options.Spec.Needed(choice) {
		if f.Cloning {
			return &f
		}
	}
	return nil
}

func (r *Recordings[Voice]) encode(ctx context.Context, path string, pcm []float32) (stored []byte, err error) {
	file, err := r.Options.File(path)
	if err != nil {
		return nil, core.Userf(err, "Your own voices need one more download for %s. Choose the voice again to see it.", r.Options.Spec.Name)
	}
	sysinfo.ReleaseMemory() // the encoder can be as large as the model
	encoder, err := ort.Open(ctx, file, ort.Options{Threads: r.Options.Threads})
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, encoder.Close())
		sysinfo.ReleaseMemory()
	}()
	return r.Encode(ctx, encoder, pcm)
}

// A file holds the key of the recording, a checksum, and the voice.

func recordingKey(name, encoder string, pcm []float32) []byte {
	h := sha256.New()
	fmt.Fprintf(h, "%s %s\n", name, encoder)
	_ = binary.Write(h, binary.LittleEndian, pcm) // a hash never fails
	return h.Sum(nil)
}

func readKept(file string, key []byte) ([]byte, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	rest, ok := bytes.CutPrefix(b, key)
	if !ok || len(rest) < sha256.Size {
		return nil, errors.New("made from another recording")
	}
	stored := rest[sha256.Size:]
	if sum := sha256.Sum256(stored); !bytes.Equal(sum[:], rest[:sha256.Size]) {
		return nil, errors.New("damaged")
	}
	return stored, nil
}

// keep fails when the voice was deleted in the meantime, so that nothing of it
// comes back.
func keep(file string, key, stored []byte) error {
	sum := sha256.Sum256(stored)
	return store.WriteInFolder(file, bytes.Join([][]byte{key, sum[:], stored}, nil))
}
