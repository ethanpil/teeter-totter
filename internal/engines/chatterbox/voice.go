package chatterbox

import (
	"embed"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/ort"
)

// voice is what the encoder made of a recording.
type voice struct {
	style   []float32 // rows that the language model reads before the text
	speaker []float32 // what makes the voice different from others
	speech  []int64   // the first ten seconds, as numbers of speech
	sound   []float32 // the same seconds as rows of pitchBands, for the decoder
}

const (
	speakerSize   = 192
	mostStyleRows = 1000 // the encoder makes 376 at most
	mostSpeech    = 250
)

// A voice is stored as the number of style rows, of speech numbers and of sound
// rows in 16 bits each, then the speech numbers, and then style, speaker and sound
// in half precision.
const voiceHeader = 6

func (v voice) bytes() []byte {
	b := binary.LittleEndian.AppendUint16(nil, uint16(len(v.style)/width))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(v.speech)))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(v.sound)/pitchBands))
	for _, id := range v.speech {
		b = binary.LittleEndian.AppendUint16(b, uint16(id))
	}
	for _, list := range [][]float32{v.style, v.speaker, v.sound} {
		half := make([]uint16, len(list))
		ort.EncodeFloat16(half, list)
		for _, h := range half {
			b = binary.LittleEndian.AppendUint16(b, h)
		}
	}
	return b
}

func parseVoice(b []byte) (voice, error) {
	if len(b) < voiceHeader || len(b)%2 != 0 {
		return voice{}, errors.New("not a voice")
	}
	all := make([]uint16, len(b)/2)
	for i := range all {
		all[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	rows, speech, sound := int(all[0]), int(all[1]), int(all[2])
	all = all[voiceHeader/2:]
	if len(all) != speech+rows*width+speakerSize+sound*pitchBands {
		return voice{}, errors.New("a voice of the wrong size")
	}
	take := func(n int) []float32 {
		out := make([]float32, n)
		ort.DecodeFloat16(out, all[:n])
		all = all[n:]
		return out
	}
	var v voice
	for _, id := range all[:speech] {
		v.speech = append(v.speech, int64(id))
	}
	all = all[speech:]
	v.style, v.speaker, v.sound = take(rows*width), take(speakerSize), take(sound*pitchBands)
	return v, v.check()
}

// even makes the lengths of speech and sound agree, as the makers do. At the end of
// a recording the encoder can make one number more than it has sound for, and the
// decoder would take the difference for something to say.
func (v *voice) even() {
	n := min(len(v.speech), len(v.sound)/(rowsPerToken*pitchBands))
	v.speech, v.sound = v.speech[:n], v.sound[:n*rowsPerToken*pitchBands]
}

// check makes sure that the networks can read the voice.
func (v voice) check() error {
	rows, sound := len(v.style)/width, len(v.sound)/pitchBands
	if rows < 1 || rows > mostStyleRows || len(v.speaker) != speakerSize ||
		len(v.speech) < 1 || len(v.speech) > mostSpeech || sound != rowsPerToken*len(v.speech) {
		return fmt.Errorf("a voice with %d, %d and %d parts", rows, len(v.speech), sound)
	}
	for _, id := range v.speech {
		if id < 0 || id >= startOfSpeech {
			return fmt.Errorf("a voice with speech %d", id)
		}
	}
	for _, list := range [][]float32{v.style, v.speaker, v.sound} {
		if err := enginekit.Finite(list); err != nil {
			return err
		}
	}
	return nil
}

//go:embed voices/*.bin
var voices embed.FS

// builtIn returns a voice that comes with the app. See voices/README.md.
func builtIn(id string) (voice, error) {
	b, err := voices.ReadFile("voices/" + id + ".bin")
	if err != nil {
		return voice{}, err
	}
	return parseVoice(b)
}
