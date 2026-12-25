package chatterbox

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/ort"
)

const (
	sampleRate = 24000
	tokenRate  = 25 // numbers of speech in a second
	width      = 768
	pitchBands = 80 // numbers in a row of voice.sound

	rowsPerToken = 2 // of voice.sound for a number of speech

	startOfSpeech = 6561 // the first number that is not a sound
	endOfSpeech   = 6562
	scoresPerStep = 6563
	silence       = 4299
	endSilences   = 3 // the makers let every clip end like this

	mostPositions = 8196
	// usualLength is enough for a voice, 300 letters and their speech. Longer
	// ones only need more memory.
	usualLength = 1000
)

// model holds the networks and what the language model has read and written.
type model struct {
	tokenizer *tokenizer

	table  *ort.Session // numbers of text or speech to rows
	writer *ort.Session // the language model
	sound  *ort.Session // speech to samples

	heard   *ort.State // of the writer, after the voice
	written *ort.State // of the writer: voice, text and speech so far
	scores  [scoresPerStep]float32
}

func openModel(ctx context.Context, o core.LoadOptions) (m *model, err error) {
	m = &model{}
	defer func() {
		if err != nil {
			err = errors.Join(err, m.close())
		}
	}()
	if err := ort.Init(""); err != nil {
		return m, err
	}
	file, err := enginekit.OnlyFile(o, "tokenizer.json")
	if err != nil {
		return m, err
	}
	if m.tokenizer, err = readTokenizer(file); err != nil {
		return m, err
	}
	for _, s := range []struct {
		pattern         string
		to              **ort.Session
		threads         int
		inputs, outputs []string // that must be there
	}{
		{"embed_tokens*.onnx", &m.table, 1, []string{"input_ids"}, []string{"inputs_embeds"}},
		{"language_model*.onnx", &m.writer, o.Threads, []string{"inputs_embeds", "attention_mask", "position_ids"}, []string{"logits"}},
		{"conditional_decoder*.onnx", &m.sound, o.Threads, []string{"speech_tokens", "speaker_embeddings", "speaker_features"}, []string{"waveform"}},
	} {
		if file, err = enginekit.OnlyFile(o, s.pattern); err != nil {
			return m, err
		}
		if *s.to, err = ort.Open(ctx, file, ort.Options{Threads: s.threads}); err != nil {
			return m, err
		}
		if err := (*s.to).Require(s.inputs, s.outputs); err != nil {
			return m, err
		}
	}
	if m.heard, err = m.writer.NewState(ort.StateOptions{Next: next, Axis: 2}); err != nil {
		return m, err
	}
	m.written, err = m.writer.NewState(ort.StateOptions{Next: next, Axis: 2, Capacity: usualLength})
	return m, err
}

// next names the output of the language model that is an input of the next step.
func next(input string) string {
	if rest, ok := strings.CutPrefix(input, "past_key_values"); ok {
		return "present" + rest
	}
	return ""
}

func (m *model) close() error {
	m.heard.Close()
	m.written.Close()
	return errors.Join(m.table.Close(), m.writer.Close(), m.sound.Close())
}

// embed looks numbers up in the tables of the model. It takes the last number
// from the table of speech and all others from the table of text; endOfText is the
// same as startOfSpeech there.
func (m *model) embed(ctx context.Context, ids ...int64) ([]float32, error) {
	in, err := ort.Tensor(ids, 1, int64(len(ids)))
	if err != nil {
		return nil, err
	}
	defer ort.Free(in)
	r, err := m.table.RunNamed(ctx, map[string]ort.Value{"input_ids": in})
	if err != nil {
		return nil, err
	}
	defer r.Free()
	rows, err := r.Floats("inputs_embeds")
	if err != nil {
		return nil, err
	}
	if len(rows) != len(ids)*width {
		return nil, fmt.Errorf("chatterbox: %d numbers for %d tokens", len(rows), len(ids))
	}
	return slices.Clone(rows), nil
}

// step lets the language model read rows. Afterwards m.scores says what it would
// write next.
func (m *model) step(ctx context.Context, st *ort.State, rows []float32) error {
	from, n := st.Len(), len(rows)/width
	mask, places := make([]int64, from+n), make([]int64, n)
	for i := range mask {
		mask[i] = 1
	}
	for i := range places {
		places[i] = int64(from + i)
	}
	in, out := make([]ort.Value, len(m.writer.Inputs)), make([]ort.Value, len(m.writer.Outputs))
	defer func() { ort.Free(in...); ort.Free(out...) }()
	var err error
	if in[m.writer.Input("inputs_embeds")], err = ort.Tensor(rows, 1, int64(n), width); err != nil {
		return err
	}
	if in[m.writer.Input("attention_mask")], err = ort.Tensor(mask, 1, int64(len(mask))); err != nil {
		return err
	}
	if in[m.writer.Input("position_ids")], err = ort.Tensor(places, 1, int64(n)); err != nil {
		return err
	}
	if err := st.Step(ctx, in, out, from+n); err != nil {
		return err
	}
	scores, err := ort.Floats(out[m.writer.Output("logits")])
	if err != nil {
		return err
	}
	if len(scores) < scoresPerStep {
		return fmt.Errorf("chatterbox: %d scores, want %d", len(scores), scoresPerStep)
	}
	copy(m.scores[:], scores[len(scores)-scoresPerStep:]) // of the last row
	return nil
}

// hear lets the language model read a voice. Every section starts from there.
func (m *model) hear(ctx context.Context, v voice) error {
	if err := m.heard.Reset(); err != nil {
		return err
	}
	return m.step(ctx, m.heard, v.style)
}

// limits keep the language model on its way.
type limits struct {
	least, most int  // numbers of speech
	unstick     bool // no endless repeats
}

const never = -1e9 // the score of what may not come next

// A model that is stuck writes the same few numbers, which are silence, again and
// again. In natural speech this many rarely have so few kinds.
const (
	stuckAfter = 15 // 0.6 s, a little more than most pauses between sentences
	stuckKinds = 3
)

// repeated returns the numbers that the end of the speech consists of, if they
// are so few that the model is stuck.
func repeated(speech []int64) []int64 {
	if len(speech) < stuckAfter {
		return nil
	}
	kinds := slices.Clone(speech[len(speech)-stuckAfter:])
	slices.Sort(kinds)
	kinds = slices.Compact(kinds)
	if len(kinds) > stuckKinds {
		return nil
	}
	return kinds
}

// write returns the speech for a text, and whether the model ended it by itself.
func (m *model) write(ctx context.Context, ids []int64, l limits, s *sampler) (speech []int64, ended bool, err error) {
	if err := m.written.CopyFrom(m.heard); err != nil {
		return nil, false, err
	}
	rows, err := m.embed(ctx, append(slices.Clip(ids), endOfText)...)
	if err != nil {
		return nil, false, err
	}
	room := mostPositions - m.written.Len() - len(rows)/width
	if room < l.least {
		return nil, false, core.Userf(nil, "This part of the text is too long for the model. Make the sections shorter.")
	}
	for range min(l.most, room) {
		if err := m.step(ctx, m.written, rows); err != nil {
			return nil, false, err
		}
		if len(speech) < l.least {
			m.scores[endOfSpeech] = never
		}
		if l.unstick {
			for _, id := range repeated(speech) {
				m.scores[id] = never
			}
		}
		id := int64(s.next(m.scores[:]))
		if id == endOfSpeech {
			return speech, true, nil
		}
		speech = append(speech, id)
		if rows, err = m.embed(ctx, id); err != nil {
			return nil, false, err
		}
	}
	return speech, false, nil
}

// decode turns speech into sound. The decoder also gets the recording of the
// voice, and makes it again before it goes on. With faster it gets the first half
// only, which saves a third of its work.
func (m *model) decode(ctx context.Context, v voice, speech []int64, faster bool) ([]float32, error) {
	const enough = 5 * tokenRate
	if faster && len(v.speech) > enough {
		v.speech, v.sound = v.speech[:enough], v.sound[:enough*rowsPerToken*pitchBands]
	}
	all := slices.Clone(v.speech)
	for _, id := range speech {
		if id < startOfSpeech {
			all = append(all, id)
		}
	}
	for range endSilences {
		all = append(all, silence)
	}
	pcm, err := m.runDecoder(ctx, v, all)
	if err != nil {
		return nil, err
	}
	const samples = sampleRate / tokenRate
	if want := (len(all) - len(v.speech)) * samples; len(pcm) != want {
		return nil, fmt.Errorf("chatterbox: the decoder made %d samples, want %d", len(pcm), want)
	}
	for i, x := range pcm {
		if math.IsNaN(float64(x)) {
			return nil, errors.New("chatterbox: the decoder made something that is not sound")
		}
		pcm[i] = max(-1, min(1, x))
	}
	return pcm, nil
}

func (m *model) runDecoder(ctx context.Context, v voice, speech []int64) ([]float32, error) {
	tokens, err := ort.Tensor(speech, 1, int64(len(speech)))
	if err != nil {
		return nil, err
	}
	defer ort.Free(tokens)
	speaker, err := ort.Tensor(v.speaker, 1, int64(len(v.speaker)))
	if err != nil {
		return nil, err
	}
	defer ort.Free(speaker)
	recording, err := ort.Tensor(v.sound, 1, int64(len(v.sound)/pitchBands), pitchBands)
	if err != nil {
		return nil, err
	}
	defer ort.Free(recording)
	r, err := m.sound.RunNamed(ctx, map[string]ort.Value{
		"speech_tokens": tokens, "speaker_embeddings": speaker, "speaker_features": recording,
	})
	if err != nil {
		return nil, err
	}
	defer r.Free()
	pcm, err := r.Floats("waveform")
	return slices.Clone(pcm), err
}
