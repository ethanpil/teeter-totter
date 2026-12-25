package sound

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
)

const wavHeaderSize = 44

// ErrWAVTooLong means that a file would pass the 4 GB that the format allows,
// which is more than 24 hours at 24 kHz.
var ErrWAVTooLong = errors.New("a WAV file cannot be larger than 4 GB")

// WAVWriter writes 16-bit mono sound as it arrives. The header is completed by
// Close; until then it says that the length is unknown, so that a file left
// behind by a crash can still be read.
type WAVWriter struct {
	w       io.WriteSeeker
	start   int64
	rate    int
	samples int64
	buf     []byte
	err     error // the first failed write; every later write returns it

	closed   bool
	closeErr error
}

// NewWAVWriter writes a preliminary header. Close completes it but leaves w open.
func NewWAVWriter(w io.WriteSeeker, sampleRate int) (*WAVWriter, error) {
	if sampleRate <= 0 {
		return nil, fmt.Errorf("wav: bad sample rate %d", sampleRate)
	}
	start, err := w.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(wavHeader(sampleRate, math.MaxUint32)); err != nil {
		return nil, err
	}
	return &WAVWriter{w: w, start: start, rate: sampleRate}, nil
}

func wavHeader(rate int, dataBytes uint32) []byte {
	riffBytes := uint32(math.MaxUint32)
	if dataBytes < math.MaxUint32-wavHeaderSize {
		riffBytes = dataBytes + wavHeaderSize - 8
	}
	b := make([]byte, 0, wavHeaderSize)
	b = append(b, "RIFF"...)
	b = binary.LittleEndian.AppendUint32(b, riffBytes)
	b = append(b, "WAVEfmt "...)
	b = binary.LittleEndian.AppendUint32(b, 16)
	b = binary.LittleEndian.AppendUint16(b, wavPCM)
	b = binary.LittleEndian.AppendUint16(b, 1) // channels
	b = binary.LittleEndian.AppendUint32(b, uint32(rate))
	b = binary.LittleEndian.AppendUint32(b, uint32(rate*2)) // bytes per second
	b = binary.LittleEndian.AppendUint16(b, 2)              // bytes per frame
	b = binary.LittleEndian.AppendUint16(b, 16)             // bits
	b = append(b, "data"...)
	return binary.LittleEndian.AppendUint32(b, dataBytes)
}

// WriteFloat32 appends samples; anything outside -1 to 1 is clipped. A write that
// fails counts for nothing: the file ends with the one before it.
func (w *WAVWriter) WriteFloat32(pcm []float32) error {
	return writeWAV(w, pcm, ToInt16)
}

// WriteInt16 appends 16-bit samples.
func (w *WAVWriter) WriteInt16(pcm []int16) error {
	return writeWAV(w, pcm, func(v int16) int16 { return v })
}

func writeWAV[T float32 | int16](w *WAVWriter, pcm []T, convert func(T) int16) error {
	if w.closed {
		return errors.New("wav: writer is closed")
	}
	if w.err != nil {
		return w.err
	}
	if (w.samples+int64(len(pcm)))*2 > math.MaxUint32-wavHeaderSize {
		w.err = ErrWAVTooLong
		return w.err
	}
	for part := range slices.Chunk(pcm, 1<<14) {
		w.buf = w.buf[:0]
		for _, v := range part {
			w.buf = binary.LittleEndian.AppendUint16(w.buf, uint16(convert(v)))
		}
		if _, w.err = w.w.Write(w.buf); w.err != nil {
			return w.err
		}
	}
	w.samples += int64(len(pcm))
	return nil
}

// Samples returns how many samples have been written.
func (w *WAVWriter) Samples() int64 { return w.samples }

// Close writes the final header and moves to the end of the sound. After a failed
// write it completes the file for what was saved before. It returns only its own
// error, so that a file that can be played is told from one that cannot.
func (w *WAVWriter) Close() error {
	if !w.closed {
		w.closed = true
		w.closeErr = w.finish()
	}
	return w.closeErr
}

func (w *WAVWriter) finish() error {
	if _, err := w.w.Seek(w.start, io.SeekStart); err != nil {
		return err
	}
	if _, err := w.w.Write(wavHeader(w.rate, uint32(w.samples*2))); err != nil {
		return err
	}
	_, err := w.w.Seek(w.start+wavHeaderSize+w.samples*2, io.SeekStart)
	return err
}

// CompleteWAV repairs a file of WAVWriter that was never closed. It keeps at most
// the given length.
func CompleteWAV(path string, seconds float64) (err error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	r, err := NewWAVReader(f)
	if err != nil {
		return err
	}
	if r.Channels != 1 || r.width != 2 {
		return fmt.Errorf("wav: %s was not made by this app", path)
	}
	st, err := f.Stat()
	if err != nil {
		return err
	}
	samples := min((st.Size()-wavHeaderSize)/2, int64(seconds*float64(r.SampleRate)+0.5))
	if err := f.Truncate(wavHeaderSize + samples*2); err != nil {
		return err
	}
	_, err = f.WriteAt(wavHeader(r.SampleRate, uint32(samples*2)), 0)
	return err
}

const (
	wavPCM        = 1
	wavFloat      = 3
	wavExtensible = 0xFFFE
)

// WAVReader reads WAV sound of any common kind (8 to 32 bits, or 32 and 64-bit
// float, any number of channels) and mixes it to mono.
type WAVReader struct {
	SampleRate int
	Channels   int
	Samples    int64 // per channel, or -1 when the file does not say

	r      *bufio.Reader
	left   int64 // bytes of sound not read yet
	width  int   // bytes per sample
	sample func([]byte) float32
	buf    []byte
}

// NewWAVReader reads the header.
func NewWAVReader(r io.Reader) (*WAVReader, error) {
	w := &WAVReader{r: bufio.NewReader(r)}
	var head [12]byte
	if _, err := io.ReadFull(w.r, head[:]); err != nil {
		return nil, fmt.Errorf("wav: header: %w", err)
	}
	if string(head[:4]) != "RIFF" || string(head[8:]) != "WAVE" {
		return nil, errors.New("wav: not a WAV file")
	}
	for {
		var chunk [8]byte
		if _, err := io.ReadFull(w.r, chunk[:]); err != nil {
			return nil, fmt.Errorf("wav: no sound data: %w", err)
		}
		size := int64(binary.LittleEndian.Uint32(chunk[4:]))
		switch string(chunk[:4]) {
		case "fmt ":
			if err := w.readFormat(size); err != nil {
				return nil, err
			}
		case "data":
			if w.sample == nil {
				return nil, errors.New("wav: sound data without a format")
			}
			w.setLength(size)
			return w, nil
		default:
			if err := w.discard(size + size%2); err != nil {
				return nil, err
			}
		}
	}
}

func (w *WAVReader) discard(n int64) error {
	if _, err := io.CopyN(io.Discard, w.r, n); err != nil {
		return fmt.Errorf("wav: cut off: %w", err)
	}
	return nil
}

func (w *WAVReader) setLength(size int64) {
	if size == 0 || size >= math.MaxUint32-wavHeaderSize { // left open by a recorder that streams or crashed
		w.left, w.Samples = math.MaxInt64, -1
		return
	}
	w.left = size
	w.Samples = size / int64(w.width*w.Channels)
}

func (w *WAVReader) readFormat(size int64) error {
	if size < 16 || size > 1<<16 {
		return fmt.Errorf("wav: bad format header of %d bytes", size)
	}
	b := make([]byte, size+size%2)
	if _, err := io.ReadFull(w.r, b); err != nil {
		return fmt.Errorf("wav: cut off: %w", err)
	}
	format := binary.LittleEndian.Uint16(b)
	w.Channels = int(binary.LittleEndian.Uint16(b[2:]))
	w.SampleRate = int(binary.LittleEndian.Uint32(b[4:]))
	bits := int(binary.LittleEndian.Uint16(b[14:]))
	if format == wavExtensible && size >= 26 {
		format = binary.LittleEndian.Uint16(b[24:])
	}
	if w.Channels < 1 || w.Channels > 64 || w.SampleRate < 1000 || w.SampleRate > 1_000_000 {
		return fmt.Errorf("wav: %d channels at %d Hz are not supported", w.Channels, w.SampleRate)
	}
	w.width = bits / 8
	w.sample = sampleDecoder(format, bits)
	if w.sample == nil {
		return fmt.Errorf("wav: format %d with %d bits is not supported", format, bits)
	}
	return nil
}

func sampleDecoder(format uint16, bits int) func([]byte) float32 {
	le := binary.LittleEndian
	switch {
	case format == wavPCM && bits == 8:
		return func(b []byte) float32 { return (float32(b[0]) - 128) / 128 }
	case format == wavPCM && bits == 16:
		return func(b []byte) float32 { return float32(int16(le.Uint16(b))) / fullScale }
	case format == wavPCM && bits == 24:
		return func(b []byte) float32 {
			return float32(int32(uint32(b[0])<<8|uint32(b[1])<<16|uint32(b[2])<<24)>>8) / (1 << 23)
		}
	case format == wavPCM && bits == 32:
		return func(b []byte) float32 { return float32(float64(int32(le.Uint32(b))) / (1 << 31)) }
	case format == wavFloat && bits == 32:
		return func(b []byte) float32 { return finite(math.Float32frombits(le.Uint32(b))) }
	case format == wavFloat && bits == 64:
		return func(b []byte) float32 { return finite(float32(math.Float64frombits(le.Uint64(b)))) }
	}
	return nil
}

// finite replaces NaN and infinity, which would spoil everything computed later.
func finite(v float32) float32 {
	if v-v != 0 {
		return 0
	}
	return v
}

// Read fills dst with mono samples. It returns io.EOF at the end, also when the
// file is shorter than its header says.
func (w *WAVReader) Read(dst []float32) (int, error) {
	frame := w.width * w.Channels
	want := min(int64(len(dst)), 1<<14, w.left/int64(frame))
	if want == 0 {
		if len(dst) == 0 {
			return 0, nil
		}
		return 0, io.EOF
	}
	w.buf = slices.Grow(w.buf[:0], int(want)*frame)[:int(want)*frame]
	n, err := io.ReadFull(w.r, w.buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return 0, err
	}
	w.left -= int64(n)
	frames := n / frame
	if frames == 0 {
		return 0, io.EOF
	}
	for i := range frames {
		var sum float32
		for c := range w.Channels {
			sum += w.sample(w.buf[i*frame+c*w.width:])
		}
		dst[i] = sum / float32(w.Channels)
	}
	return frames, nil
}
