// Package lame writes mono sound as an MP3 file with a statically linked LAME 3.100.
package lame

/*
#include <stdlib.h>
#include <lame/lame.h>

static lame_global_flags *tt_open(int in_rate, int out_rate, int kbps, int quality) {
	lame_global_flags *g = lame_init();
	if (!g) return NULL;
	lame_set_errorf(g, NULL); // nothing on stderr
	lame_set_debugf(g, NULL);
	lame_set_msgf(g, NULL);
	lame_set_num_channels(g, 1);
	lame_set_mode(g, MONO);
	lame_set_in_samplerate(g, in_rate);
	lame_set_out_samplerate(g, out_rate);
	lame_set_VBR(g, vbr_off);
	lame_set_brate(g, kbps);
	lame_set_quality(g, quality);
	lame_set_write_id3tag_automatic(g, 0); // the ID3 tag is written in Go
	lame_set_bWriteVbrTag(g, 1);           // Info frame: gapless data, exact length
	if (lame_init_params(g) < 0) { lame_close(g); return NULL; }
	return g;
}
static int tt_brate(lame_global_flags *g) { return lame_get_brate(g); }
*/
import "C"

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"unicode/utf16"
	"unsafe"
)

// Tags goes into an ID3v2.3 header. Empty fields are left out.
type Tags struct{ Title, Artist, Album, Comment string }

// Options for NewWriter. Bitrate 0 means 128 kbps.
type Options struct {
	SampleRate int // of the sound: 8000 to 96000
	Bitrate    int // kbps, constant; one of Bitrates
	Tags       Tags
}

// Bitrates (kbps) valid for every input rate used by the app.
var Bitrates = []int{64, 96, 128, 160, 192, 256, 320}

// mp3Rates are the sample rates an MP3 file can have.
var mp3Rates = []int{8000, 11025, 12000, 16000, 22050, 24000, 32000, 44100, 48000}

// OutputRate is the sample rate of the MP3 for sound at rate in. LAME resamples
// when they differ. Below 16 kHz MP3 stops at 64 kbps and below 32 kHz at 160, so
// higher bitrates need a higher rate, if possible a multiple of in.
func OutputRate(in, kbps int) int {
	lowest := in
	switch {
	case kbps > 160:
		lowest = max(in, 32000)
	case kbps > 64:
		lowest = max(in, 16000)
	}
	fits := slices.DeleteFunc(slices.Clone(mp3Rates), func(r int) bool { return r < lowest })
	if len(fits) == 0 {
		return 48000
	}
	if i := slices.IndexFunc(fits, func(r int) bool { return r%in == 0 }); i >= 0 {
		return fits[i]
	}
	return fits[0]
}

const chunk = 1 << 14 // samples per cgo call

// Writer encodes to an io.Writer. If that can also seek, Close goes back and
// writes the exact length to the start of the file. Not safe for concurrent use.
type Writer struct {
	w    io.Writer
	g    *C.lame_global_flags // nil once closed
	buf  []byte
	f32  []float32
	base int64 // offset of the first MP3 frame
	err  error // the first failed write; every later write returns it

	closeErr error
}

// NewWriter writes the ID3 tag and prepares the encoder. Call Close always.
func NewWriter(w io.Writer, o Options) (*Writer, error) {
	if o.Bitrate == 0 {
		o.Bitrate = 128
	}
	if o.SampleRate < 8000 || o.SampleRate > 96000 {
		return nil, fmt.Errorf("lame: unsupported sample rate %d", o.SampleRate)
	}
	rate := OutputRate(o.SampleRate, o.Bitrate)
	g := C.tt_open(C.int(o.SampleRate), C.int(rate), C.int(o.Bitrate), 2)
	if g == nil {
		return nil, fmt.Errorf("lame: unsupported settings (%d Hz, %d kbps)", o.SampleRate, o.Bitrate)
	}
	if got := int(C.tt_brate(g)); got != o.Bitrate {
		C.lame_close(g)
		return nil, fmt.Errorf("lame: %d kbps is not possible at %d Hz (LAME chose %d)", o.Bitrate, o.SampleRate, got)
	}
	samples := chunk * rate / o.SampleRate // of the MP3, for one call
	e := &Writer{w: w, g: g, buf: make([]byte, max(chunk, samples)*5/4+7200)}
	if s, ok := w.(io.Seeker); ok {
		e.base, e.err = s.Seek(0, io.SeekCurrent)
	} else {
		C.lame_set_bWriteVbrTag(g, 0) // the frame could not be filled in later
	}
	tag := o.Tags.id3v23()
	e.write(tag)
	e.base += int64(len(tag))
	if e.err != nil {
		C.lame_close(g)
		return nil, e.err
	}
	return e, nil
}

func (e *Writer) write(b []byte) {
	if e.err != nil || len(b) == 0 {
		return
	}
	_, e.err = e.w.Write(b)
}

// take writes the n bytes that LAME put into buf; n below zero is an error code.
func (e *Writer) take(n C.int) error {
	if n < 0 {
		e.err = fmt.Errorf("lame: encoder error %d", int(n))
	} else {
		e.write(e.buf[:n])
	}
	return e.err
}

var errClosed = errors.New("lame: writer is closed")

// WriteFloat32 encodes samples in the range -1...1; anything outside is clipped.
func (e *Writer) WriteFloat32(pcm []float32) error {
	for len(pcm) > 0 {
		if e.g == nil {
			return errClosed
		}
		if e.err != nil {
			return e.err
		}
		n := min(len(pcm), chunk)
		e.f32 = append(e.f32[:0], pcm[:n]...)
		for i, v := range e.f32 {
			switch {
			case v != v: // NaN
				e.f32[i] = 0
			case v > 1:
				e.f32[i] = 1
			case v < -1:
				e.f32[i] = -1
			}
		}
		p := (*C.float)(unsafe.Pointer(&e.f32[0]))
		if err := e.take(C.lame_encode_buffer_ieee_float(e.g, p, p, C.int(n), (*C.uchar)(&e.buf[0]), C.int(len(e.buf)))); err != nil {
			return err
		}
		pcm = pcm[n:]
	}
	return e.err
}

// WriteInt16 encodes 16-bit samples.
func (e *Writer) WriteInt16(pcm []int16) error {
	for len(pcm) > 0 {
		if e.g == nil {
			return errClosed
		}
		if e.err != nil {
			return e.err
		}
		n := min(len(pcm), chunk)
		p := (*C.short)(unsafe.Pointer(&pcm[0]))
		if err := e.take(C.lame_encode_buffer(e.g, p, p, C.int(n), (*C.uchar)(&e.buf[0]), C.int(len(e.buf)))); err != nil {
			return err
		}
		pcm = pcm[n:]
	}
	return e.err
}

// Close flushes the encoder and frees it. It does not close the io.Writer. It
// returns only its own error: after a failed write there is nothing to complete,
// and what was written before can be played as it is.
func (e *Writer) Close() error {
	if e.g == nil {
		return e.closeErr
	}
	if e.err == nil {
		e.closeErr = e.finish()
	}
	C.lame_close(e.g)
	e.g = nil
	return e.closeErr
}

func (e *Writer) finish() error {
	if err := e.take(C.lame_encode_flush(e.g, (*C.uchar)(&e.buf[0]), C.int(len(e.buf)))); err != nil {
		return err
	}
	if s, ok := e.w.(io.WriteSeeker); ok {
		return e.writeInfoFrame(s)
	}
	return nil
}

// writeInfoFrame fills the first frame, which LAME left empty, with the length
// and the number of padding samples.
func (e *Writer) writeInfoFrame(s io.WriteSeeker) error {
	n := int(C.lame_get_lametag_frame(e.g, (*C.uchar)(&e.buf[0]), C.size_t(len(e.buf))))
	if n == 0 || n > len(e.buf) {
		return nil // nothing was encoded
	}
	if _, err := s.Seek(e.base, io.SeekStart); err != nil {
		return err
	}
	if _, err := s.Write(e.buf[:n]); err != nil {
		return err
	}
	_, err := s.Seek(0, io.SeekEnd)
	return err
}

// id3v23 builds an ID3v2.3 tag with UTF-16 text, the form that Windows Explorer,
// Finder/Music and every player reads.
func (t Tags) id3v23() []byte {
	var frames []byte
	add := func(id string, body []byte) {
		frames = append(frames, id...)
		frames = binary.BigEndian.AppendUint32(frames, uint32(len(body)))
		frames = append(frames, 0, 0)
		frames = append(frames, body...)
	}
	u16 := func(s string) []byte {
		b := []byte{0xFF, 0xFE}
		for _, u := range utf16.Encode([]rune(s)) {
			b = binary.LittleEndian.AppendUint16(b, u)
		}
		return b
	}
	for _, f := range [][2]string{{"TIT2", t.Title}, {"TPE1", t.Artist}, {"TALB", t.Album}} {
		if f[1] != "" {
			add(f[0], append([]byte{1}, u16(f[1])...))
		}
	}
	if t.Comment != "" {
		b := append([]byte{1}, "eng"...)
		b = append(b, 0xFF, 0xFE, 0, 0) // empty description
		add("COMM", append(b, u16(t.Comment)...))
	}
	if len(frames) == 0 {
		return nil
	}
	n := len(frames)
	return append([]byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 0x7F), byte(n >> 14 & 0x7F), byte(n >> 7 & 0x7F), byte(n & 0x7F)}, frames...)
}
