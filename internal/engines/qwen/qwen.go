// Package qwen runs Qwen3-TTS 1.7B by the Qwen team of Alibaba Cloud
// (github.com/QwenLM/Qwen3-TTS) in the ONNX version of QWEN TTS Studio. A language
// model writes speech in frames of 80 ms, and a decoder turns them into sound. One
// version has ready-made voices that follow written instructions, and the other one
// invents a voice from a description.
//
// Both networks together need much memory, so only one of them is loaded at a time.
package qwen

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/ort"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
)

func init() {
	core.RegisterEngine("qwen", core.EngineType{New: open, Unsupported: unsupported})
}

type engine struct {
	options   core.LoadOptions
	designs   bool // the instruction describes the voice
	tokenizer tokenizer
	tables    *tables
	writer    *writer // nil once it made room for the decoder
}

func open(ctx context.Context, o core.LoadOptions) (core.Engine, error) {
	e := &engine{options: o, designs: o.Spec.DesignsVoice(o.Choice.Variant)}
	if err := e.load(ctx); err != nil {
		return nil, fmt.Errorf("loading Qwen3-TTS: %w", errors.Join(err, e.Close()))
	}
	return e, nil
}

func (e *engine) load(ctx context.Context) error {
	if err := ort.Init(""); err != nil {
		return err
	}
	file, err := enginekit.OnlyFile(e.options, "tokenizer.json")
	if err != nil {
		return err
	}
	if e.tokenizer, err = readTokenizer(file); err != nil {
		return err
	}
	if e.tables, err = openTables(e.options); err != nil {
		return err
	}
	return e.needWriter(ctx)
}

func (e *engine) SampleRate(string) int { return sampleRate }

// Asleep: the language model makes room for the decoder at the end of a section.
func (e *engine) Asleep() bool { return e.writer == nil }

func (e *engine) Close() error {
	err := e.dropWriter()
	if e.tables != nil {
		err = errors.Join(err, e.tables.close())
		e.tables = nil
	}
	return err
}

// needWriter loads the language model, unless it is there.
func (e *engine) needWriter(ctx context.Context) (err error) {
	if e.writer == nil {
		e.writer, err = openWriter(ctx, e.options, e.tables)
	}
	return err
}

func (e *engine) dropWriter() error {
	err := e.writer.close()
	e.writer = nil
	return err
}

func (e *engine) Speak(ctx context.Context, in core.Input, emit func([]float32) error) (core.Trace, error) {
	s := settingsOf(in)
	t := e.tokenizer.read(in.Text(), s.prepare)
	trace := core.Trace{Sent: t.words, Tokens: len(t.ids)}
	if !speakable(t.words) {
		trace.Notes = append(trace.Notes, "There is nothing in this part that the model can say.")
		return trace, nil
	}
	p, err := e.newPrompt(in, t)
	if err != nil {
		return trace, err
	}
	if err := prepare(&trace, func() error { return e.needWriter(ctx) }); err != nil {
		return trace, err
	}
	speech, ended, err := e.write(ctx, p, t.size, s, in.Seed)
	if err != nil {
		return trace, err
	}
	judge(&trace, t, len(speech), ended)
	if len(speech) == 0 {
		return trace, nil
	}
	err = e.decode(ctx, speech, s.decoding, emit, &trace)
	return trace, err
}

// prepare runs work that takes as long for one word as for a whole part, so that
// it does not count as the speed of the model.
func prepare(trace *core.Trace, work func() error) error {
	began := time.Now()
	err := work()
	trace.PrepareSecs += time.Since(began).Seconds()
	return err
}

// judge notes what is suspicious about the length of the speech.
func judge(trace *core.Trace, t text, frames int, ended bool) {
	seconds := float64(frames*frameSamples) / sampleRate
	switch {
	case !ended:
		enginekit.CutOff(trace, seconds, t.words)
	case t.size.tooLong(frames):
		trace.Incomplete = true
		trace.Notes = append(trace.Notes, fmt.Sprintf("This part takes %.0f seconds, which is long for its text. The model may have said something else. "+
			"Slow speech can be the reason too. Listen to it, and regenerate it if it is wrong: %s", seconds, t.words))
	}
}

func (e *engine) write(ctx context.Context, p prompt, n size, s settings, seed int64) ([]frame, bool, error) {
	rows, err := e.tables.rows(ctx, p.positions())
	if err != nil {
		return nil, false, err
	}
	return e.writer.write(ctx, rows, n.usual(), n.most(s.longest), s.style, seed)
}

// decode makes room first: the language model is loaded again for the next part.
func (e *engine) decode(ctx context.Context, speech []frame, d decoding, emit func([]float32) error, trace *core.Trace) (err error) {
	if err := e.dropWriter(); err != nil {
		return err
	}
	sysinfo.ReleaseMemory() // the decoder needs it
	var decoder *ort.Session
	err = prepare(trace, func() (err error) {
		decoder, err = openNetwork(ctx, e.options, "decoder_12hz_fp32.onnx", e.options.Threads, []string{"audio_codes"}, []string{"wav"})
		return err
	})
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, decoder.Close())
		sysinfo.ReleaseMemory() // and so does the language model for the next part
	}()
	return decode(ctx, decoder, speech, d, emit)
}

// settings are the controls in the units of the model.
type settings struct {
	style    style
	longest  float64 // times the usual limit
	prepare  bool
	decoding decoding
}

func settingsOf(in core.Input) settings {
	whole := func(id string, usual float64) int { return int(math.Round(in.Setting(id, usual))) }
	return settings{
		style: style{
			main:    sampling{in.Setting("temperature", 0.9), whole("top_k", 50), in.Setting("top_p", 1)},
			details: sampling{in.Setting("detail_temperature", 0.9), whole("detail_top_k", 50), in.Setting("detail_top_p", 1)},
			penalty: in.Setting("repetition_penalty", 1.05),
		},
		longest:  in.Setting("length_limit", 1),
		prepare:  in.Setting("prepare", 1) != 0,
		decoding: decoding{block: max(1, whole("decode_block", 150)), before: max(0, whole("decode_before", 25))},
	}
}
