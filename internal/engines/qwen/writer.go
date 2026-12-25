package qwen

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/ort"
)

const (
	details      = 15 // numbers of a frame after the first one
	detailWidth  = 1024
	shortest     = 2 // frames
	pastAxis     = 2 // of the tensors that remember what was read and written
	detailThread = 4 // more make the small network slower
)

// frame is 80 ms of speech. The first number says most, and the others add detail.
type frame [1 + details]int64

// writer is the language model. It writes the first number of a frame, and a small
// network writes the others, one by one.
type writer struct {
	tables *tables
	main   *ort.Session
	small  *ort.Session
	heads  [details]*ort.Session // turn what the small network thinks into scores

	// The tensors of the small network lie over these slices, and are used again
	// for every number.
	past    *ort.State
	first   []float32 // what the main network thinks, and the first number
	next    []float32 // the number before
	place   []int64   // of next
	scores  []float32
	firstIn []ort.Value
	nextIn  []ort.Value
	thought ort.Value
	score   ort.Value
}

func openWriter(ctx context.Context, o core.LoadOptions, t *tables) (w *writer, err error) {
	w = &writer{
		tables: t,
		first:  make([]float32, 2*width), next: make([]float32, width), place: make([]int64, 1),
		scores: make([]float32, soundCodes),
	}
	defer func() {
		if err != nil {
			w, err = nil, errors.Join(err, w.close())
		}
	}()
	if w.main, err = openNetwork(ctx, o, "talker_q8.onnx", o.Threads,
		[]string{"inputs_embeds", "attention_mask", "position_ids"}, []string{"logits", "last_hidden"}); err != nil {
		return w, err
	}
	if w.small, err = openNetwork(ctx, o, "cp_backbone_q8.onnx", min(o.Threads, detailThread),
		[]string{"inputs_embeds", "position_ids"}, []string{"last_hidden"}); err != nil {
		return w, err
	}
	for i := range w.heads {
		if w.heads[i], err = openNetwork(ctx, o, fmt.Sprintf("head_%d_q8.onnx", i), 1, []string{"last_hidden"}, []string{"logits"}); err != nil {
			return w, err
		}
	}
	return w, w.prepare()
}

func openNetwork(ctx context.Context, o core.LoadOptions, name string, threads int, inputs, outputs []string) (*ort.Session, error) {
	file, err := enginekit.OnlyFile(o, name)
	if err != nil {
		return nil, err
	}
	s, err := ort.Open(ctx, file, ort.Options{Threads: threads})
	if err != nil {
		return nil, err
	}
	if err := s.Require(inputs, outputs); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

// prepare makes the tensors of the small network.
func (w *writer) prepare() (err error) {
	if w.past, err = w.small.NewState(ort.StateOptions{Next: remembered, Axis: pastAxis, Capacity: 1 + details}); err != nil {
		return err
	}
	inputs := func(rows []float32, places []int64) ([]ort.Value, error) {
		in := make([]ort.Value, len(w.small.Inputs))
		var err, err2 error
		in[w.small.Input("inputs_embeds")], err = ort.Tensor(rows, 1, int64(len(places)), width)
		in[w.small.Input("position_ids")], err2 = ort.Tensor(places, 1, int64(len(places)))
		return in, errors.Join(err, err2)
	}
	if w.firstIn, err = inputs(w.first, []int64{0, 1}); err != nil {
		return err
	}
	if w.nextIn, err = inputs(w.next, w.place); err != nil {
		return err
	}
	if w.thought, err = ort.Tensor(make([]float32, detailWidth), 1, 1, detailWidth); err != nil {
		return err
	}
	w.score, err = ort.Tensor(w.scores, 1, 1, soundCodes)
	return err
}

// remembered names the output that becomes an input of the next step.
func remembered(input string) string {
	if rest, ok := strings.CutPrefix(input, "past_"); ok {
		return "present_" + rest
	}
	return ""
}

func (w *writer) close() error {
	if w == nil {
		return nil
	}
	ort.Free(w.firstIn...)
	ort.Free(w.nextIn...)
	ort.Free(w.thought, w.score)
	w.thought, w.score = nil, nil
	w.past.Close()
	errs := []error{w.main.Close(), w.small.Close()}
	for _, h := range w.heads {
		errs = append(errs, h.Close())
	}
	return errors.Join(errs...)
}

// style is how the numbers are chosen.
type style struct {
	main, details sampling
	penalty       float64 // for first numbers that were used before
}

// write returns the speech for the rows of a prompt, and whether the model ended it
// by itself. usual and most are lengths in frames.
func (w *writer) write(ctx context.Context, rows []float32, usual, most int, how style, seed int64) (speech []frame, ended bool, err error) {
	past, err := w.main.NewState(ort.StateOptions{Next: remembered, Axis: pastAxis, Capacity: len(rows)/width + usual})
	if err != nil {
		return nil, false, err
	}
	defer past.Close()
	scores, thought := make([]float32, speechCodes), make([]float32, width)
	used, choose := map[int]bool{}, newSampler(seed)
	for len(speech) < most {
		if err := w.read(ctx, past, rows, scores, thought); err != nil {
			return nil, false, err
		}
		discourage(scores, used, float32(how.penalty))
		onlySounds(scores, len(speech) >= shortest)
		id := choose.next(scores, how.main)
		if id == speechEnd {
			return speech, true, nil
		}
		used[id] = true
		f := frame{int64(id)}
		if rows, err = w.detail(ctx, &f, thought, choose, how.details); err != nil {
			return nil, false, err
		}
		speech = append(speech, f)
	}
	return speech, false, nil
}

// onlySounds takes the chance away from numbers that are not sounds, except from
// the end if it is allowed.
func onlySounds(scores []float32, end bool) {
	for id := soundCodes; id < len(scores); id++ {
		if id != speechEnd || !end {
			scores[id] = never
		}
	}
}

// read lets the main network read rows. Afterwards scores says what it would write
// next, and thought is for the small network.
func (w *writer) read(ctx context.Context, past *ort.State, rows, scores, thought []float32) error {
	from, n := past.Len(), len(rows)/width
	mask, places := make([]int64, from+n), make([]int64, n)
	for i := range mask {
		mask[i] = 1
	}
	for i := range places {
		places[i] = int64(from + i)
	}
	in, out := make([]ort.Value, len(w.main.Inputs)), make([]ort.Value, len(w.main.Outputs))
	defer func() { ort.Free(in...); ort.Free(out...) }()
	var errs [5]error
	in[w.main.Input("inputs_embeds")], errs[0] = ort.Tensor(rows, 1, int64(n), width)
	in[w.main.Input("attention_mask")], errs[1] = ort.Tensor(mask, 1, int64(len(mask)))
	in[w.main.Input("position_ids")], errs[2] = ort.Tensor(places, 1, int64(n))
	out[w.main.Output("logits")], errs[3] = ort.Tensor(scores, 1, 1, speechCodes)
	out[w.main.Output("last_hidden")], errs[4] = ort.Tensor(thought, 1, 1, width)
	if err := errors.Join(errs[:]...); err != nil {
		return err
	}
	return past.Step(ctx, in, out, from+n)
}

// detail adds the other numbers to a frame. It returns the row that the main
// network reads next, which is the sum of the rows of all numbers.
func (w *writer) detail(ctx context.Context, f *frame, thought []float32, choose *sampler, how sampling) ([]float32, error) {
	if err := w.past.Reset(); err != nil {
		return nil, err
	}
	copy(w.first, thought)
	clear(w.first[width:])
	if err := w.tables.speech.add(w.first[width:], f[0]); err != nil {
		return nil, err
	}
	sum := make([]float32, width)
	for i := range sum {
		sum[i] = w.tables.pad[i] + w.first[width+i]
	}
	in := w.firstIn
	for i := range details {
		if err := w.think(ctx, i, in); err != nil {
			return nil, err
		}
		id := int64(choose.next(w.scores, how))
		f[1+i] = id
		clear(w.next)
		if err := w.tables.details.add(w.next, int64(i)*soundCodes+id); err != nil {
			return nil, err
		}
		for k, x := range w.next {
			sum[k] += x
		}
		w.place[0] = int64(i + 2)
		in = w.nextIn
	}
	return sum, nil
}

// think fills in w.scores for a detail.
func (w *writer) think(ctx context.Context, detail int, in []ort.Value) error {
	out := make([]ort.Value, len(w.small.Outputs))
	out[w.small.Output("last_hidden")] = w.thought
	if err := w.past.Step(ctx, in, out, detail+2); err != nil {
		return err
	}
	return w.heads[detail].Run(ctx, []ort.Value{w.thought}, []ort.Value{w.score})
}
