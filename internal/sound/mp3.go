package sound

/*
#cgo CFLAGS: -DTT_NATIVE=1
#cgo linux,amd64 CFLAGS: -I${SRCDIR}/../../third_party/linux_amd64/include
#cgo linux,amd64 LDFLAGS: -L${SRCDIR}/../../third_party/linux_amd64/lib -ldr_mp3 -lm
#cgo windows,amd64 CFLAGS: -I${SRCDIR}/../../third_party/windows_amd64/include
#cgo windows,amd64 LDFLAGS: -L${SRCDIR}/../../third_party/windows_amd64/lib -ldr_mp3
#cgo darwin,amd64 CFLAGS: -I${SRCDIR}/../../third_party/darwin_amd64/include
#cgo darwin,amd64 LDFLAGS: -L${SRCDIR}/../../third_party/darwin_amd64/lib -ldr_mp3
#cgo darwin,arm64 CFLAGS: -I${SRCDIR}/../../third_party/darwin_arm64/include
#cgo darwin,arm64 LDFLAGS: -L${SRCDIR}/../../third_party/darwin_arm64/lib -ldr_mp3

#include <stdlib.h>
#define DR_MP3_NO_STDIO
#include <dr_mp3.h>

static drmp3 *tt_open(const void *data, size_t size) {
	drmp3 *d = malloc(sizeof *d);
	if (d && !drmp3_init_memory(d, data, size, NULL)) {
		free(d);
		return NULL;
	}
	return d;
}
static void tt_close(drmp3 *d) {
	drmp3_uninit(d);
	free(d);
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// decodeMP3 decodes a whole file to mono. It stops with errTooLong when there is
// more than limit seconds of sound. The padding that MP3 encoders add is removed
// when the file says how much there is.
//
// dr_mp3 is used because go-mp3 0.3.4 loses the padding byte of frames below
// 32 kHz, which garbles for example files of 22.05 kHz and 96 kbit/s.
func decodeMP3(file []byte, limit float64) (Clip, error) {
	if len(file) == 0 {
		return Clip{}, errNoMP3
	}
	data := C.CBytes(file) // the decoder keeps this pointer
	defer C.free(data)
	d := C.tt_open(data, C.size_t(len(file)))
	if d == nil {
		return Clip{}, errNoMP3
	}
	defer C.tt_close(d)
	rate, channels := int(d.sampleRate), int(d.channels)
	clip := Clip{SampleRate: rate}
	buf := make([]float32, 4096*channels)
	for {
		n := int(C.drmp3_read_pcm_frames_f32(d, 4096, (*C.float)(unsafe.Pointer(&buf[0]))))
		if n == 0 {
			break
		}
		for i := range n {
			var sum float32
			for _, v := range buf[i*channels : (i+1)*channels] {
				sum += v
			}
			clip.PCM = append(clip.PCM, sum/float32(channels))
		}
		if clip.Seconds() > limit {
			return Clip{}, errTooLong
		}
	}
	if len(clip.PCM) == 0 {
		return Clip{}, errNoMP3
	}
	return clip, nil
}

var errNoMP3 = errors.New("mp3: no MP3 sound found")
