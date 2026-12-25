package pocket

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
)

// bundle is bundle.json: what the makers of the ONNX files wrote down about one
// language version of the model.
type bundle struct {
	SampleRate      int     `json:"sample_rate"`
	FrameRate       float64 `json:"frame_rate"`
	SamplesPerFrame int     `json:"samples_per_frame"`
	LatentDim       int     `json:"latent_dim"`
	Width           int     `json:"conditioning_dim"` // of the numbers for text and voices
	FlowType        string  `json:"flow_type"`
	EndThreshold    float64 `json:"eos_threshold"`
	MaxPositions    int     `json:"flow_lm_max_positions"`
	TailFrames      *int    `json:"model_recommended_frames_after_eos"`

	textRules

	SpeechState []stateEntry `json:"flow_lm_state_manifest"`
	SoundState  []stateEntry `json:"mimi_state_manifest"`
}

// stateEntry describes a tensor that a model returns and wants back.
type stateEntry struct {
	Input  string `json:"input_name"`
	Output string `json:"output_name"`
	Type   string `json:"dtype"`
	Fill   string `json:"fill"`
}

func readBundle(file string) (*bundle, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	b := &bundle{MaxPositions: 1000}
	if err := json.Unmarshal(raw, b); err != nil {
		return nil, fmt.Errorf("bundle.json: %w", err)
	}
	within := func(v, least, most int) bool { return v >= least && v <= most }
	if !within(b.SampleRate, 8000, 96000) || !within(b.SamplesPerFrame, 1, b.SampleRate) || !within(b.LatentDim, 1, 4096) ||
		!within(b.Width, 1, 1<<16) || !within(b.MaxPositions, 100, 1<<20) {
		return nil, errors.New("bundle.json holds impossible sizes")
	}
	if rate := float64(b.SampleRate) / float64(b.SamplesPerFrame); math.Abs(rate-b.FrameRate) > 0.01 {
		return nil, fmt.Errorf("bundle.json: %v frames a second do not fit %d samples a frame", b.FrameRate, b.SamplesPerFrame)
	}
	switch b.FlowType {
	case flowSteps, flowDirect:
	default:
		return nil, fmt.Errorf("bundle.json: unknown flow type %q", b.FlowType)
	}
	for _, s := range append(b.SpeechState, b.SoundState...) {
		if s.Fill != "zeros" && s.Fill != "empty" && (s.Fill != "ones" || s.Type != "bool") {
			return nil, fmt.Errorf("bundle.json: state %s cannot start with %s", s.Input, s.Fill)
		}
	}
	return b, nil
}

// next returns the output that becomes a state input, for ort.StateOptions.
func next(list []stateEntry) func(input string) string {
	outputs := map[string]string{}
	for _, s := range list {
		outputs[s.Input] = s.Output
	}
	return func(input string) string { return outputs[input] }
}

// embedding is a stretch of sound or text as the model takes it: one row of
// numbers for every frame.
type embedding struct {
	width int
	data  []float32
}

func (e embedding) frames() int { return len(e.data) / e.width }

// first keeps the first n frames at most.
func (e embedding) first(n int) embedding {
	return embedding{e.width, e.data[:min(n, e.frames())*e.width]}
}

const maxVoiceBytes = 64 << 20

// readVoice reads a voice file: the width, the count of numbers, and the
// numbers, all with the highest byte first.
func readVoice(file string, width int) (embedding, error) {
	st, err := os.Stat(file)
	if err != nil {
		return embedding{}, err
	}
	if st.Size() > maxVoiceBytes {
		return embedding{}, errors.New("the voice file is too large")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return embedding{}, err
	}
	return parseVoice(b, width)
}

func parseVoice(b []byte, width int) (embedding, error) {
	if len(b) < 8 {
		return embedding{}, errors.New("the voice file is too short")
	}
	have, count := int(binary.BigEndian.Uint32(b)), int(binary.BigEndian.Uint32(b[4:]))
	b = b[8:]
	if have != width || count != len(b)/4 || len(b)%4 != 0 || count == 0 || count%width != 0 {
		return embedding{}, fmt.Errorf("the voice file has %d bytes for %d numbers in rows of %d, want rows of %d", len(b), count, have, width)
	}
	e := embedding{width, make([]float32, count)}
	for i := range e.data {
		e.data[i] = math.Float32frombits(binary.BigEndian.Uint32(b[4*i:]))
	}
	return e, checkFinite(e.data)
}

func (e embedding) bytes() []byte {
	b := make([]byte, 8, 8+4*len(e.data))
	binary.BigEndian.PutUint32(b, uint32(e.width))
	binary.BigEndian.PutUint32(b[4:], uint32(len(e.data)))
	for _, v := range e.data {
		b = binary.BigEndian.AppendUint32(b, math.Float32bits(v))
	}
	return b
}

func checkFinite(data []float32) error {
	for _, v := range data {
		if v-v != 0 {
			return errors.New("the file holds numbers that are not finite")
		}
	}
	return nil
}

// readVector reads a .npy file of NumPy with one row of numbers.
func readVector(file string, width int) ([]float32, error) {
	const fixed = 10
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if len(b) < fixed || !bytes.HasPrefix(b, []byte("\x93NUMPY\x01")) {
		return nil, errors.New("not a NumPy file of version 1")
	}
	size := fixed + int(binary.LittleEndian.Uint16(b[8:]))
	if len(b) != size+4*width || !strings.Contains(string(b[fixed:size]), "'<f4'") {
		return nil, fmt.Errorf("want %d numbers of 4 bytes in the NumPy file", width)
	}
	out := make([]float32, width)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[size+4*i:]))
	}
	return out, checkFinite(out)
}
