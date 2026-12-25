package ort

import (
	"context"
	"fmt"
	"slices"
)

// State carries tensors from one run to the next, such as the key/value cache of
// a speech model that works step by step. It keeps two sets of buffers and swaps
// them: a run reads one and writes the other, so nothing is allocated or copied
// per step. Without it, every step would copy the whole cache.
//
//	state, err := session.NewState(ort.StateOptions{Next: rename, Axis: 2, Capacity: 500})
//	in[0] = ...            // the ordinary inputs; state fills in its own
//	err = state.Step(ctx, in, out, state.Len()+1)
type State struct {
	session *Session
	axis    int
	slots   []slot
	current int // which buffers hold the past
	length  int
}

// StateOptions describes how a model passes its state on.
type StateOptions struct {
	// Next names the output that becomes this input of the next run, or "" for an
	// ordinary input.
	Next func(input string) string
	// Axis is the dimension that grows with every step. State tensors whose size
	// is fixed there keep their shape. Other open dimensions are taken as 1.
	Axis int
	// Capacity is the length to reserve. A longer state grows by itself.
	Capacity int
}

// slot is one state tensor.
type slot struct {
	in, out int // positions in Session.Inputs and Outputs
	typ     DataType
	dims    []int64
	grows   bool
	unit    int // bytes per step of a growing tensor, else of the whole tensor
	buf     [2][]byte
	past    Value // over buf[State.current]
}

// NewState prepares an empty state: length 0 and all fixed tensors zero.
func (s *Session) NewState(o StateOptions) (*State, error) {
	st := &State{session: s, axis: o.Axis}
	for i, in := range s.Inputs {
		next := o.Next(in.Name)
		if next == "" {
			continue
		}
		sl, err := s.newSlot(i, next, o.Axis)
		if err != nil {
			return nil, fmt.Errorf("ort: %s: state %q: %w", s.name, in.Name, err)
		}
		st.slots = append(st.slots, sl)
	}
	if len(st.slots) == 0 {
		return nil, fmt.Errorf("ort: %s has no state", s.name)
	}
	for i := range st.slots {
		st.slots[i].reserve(0, max(1, o.Capacity))
		st.slots[i].reserve(1, max(1, o.Capacity))
	}
	if err := st.Reset(); err != nil {
		st.Close()
		return nil, err
	}
	return st, nil
}

func (s *Session) newSlot(input int, next string, axis int) (slot, error) {
	in := s.Inputs[input]
	sl := slot{in: input, out: s.Output(next), typ: in.Type, dims: slices.Clone(in.Dims), unit: elementSize(in.Type)}
	switch {
	case sl.out < 0:
		return sl, fmt.Errorf("the model has no output %q", next)
	case s.Outputs[sl.out].Type != in.Type:
		return sl, fmt.Errorf("output %q has another type", next)
	case len(in.Dims) == 0:
		return sl, fmt.Errorf("its shape is not known")
	case sl.unit == 0:
		return sl, fmt.Errorf("unsupported type %v", in.Type)
	}
	for i, d := range sl.dims {
		switch {
		case d < 0 && i == axis:
			sl.grows = true
		case d < 0:
			sl.dims[i] = 1
			fallthrough
		default:
			sl.unit *= int(sl.dims[i])
		}
	}
	return sl, nil
}

// reserve makes buffer b long enough. Its contents are lost when it grows.
func (sl *slot) reserve(b, length int) {
	need := sl.unit
	if sl.grows {
		need *= length
		if have := len(sl.buf[b]); need > have {
			need = max(need, have+have/2) // a longer state is likely to grow on
		}
	}
	if need = max(1, need); need > len(sl.buf[b]) {
		sl.buf[b] = make([]byte, need)
	}
}

// tensor makes a tensor of the given length over buffer b.
func (sl *slot) tensor(b, axis, length int) (Value, error) {
	dims := sl.dims
	if sl.grows {
		dims = slices.Clone(dims)
		dims[axis] = int64(length)
	}
	return overBytes(sl.typ, sl.buf[b], dims)
}

// used returns the part of the current buffer that holds data.
func (st *State) used(sl *slot) []byte {
	if sl.grows {
		return sl.buf[st.current][:sl.unit*st.length]
	}
	return sl.buf[st.current][:sl.unit]
}

// Len is the current length along the growing dimension.
func (st *State) Len() int { return st.length }

// Step runs the model with the state filled in at its places in in and out, which
// are laid out as for Session.Run. length is how long the state is afterwards,
// usually Len plus the number of new steps. If the run fails or is cancelled, the
// state stays as it was.
func (st *State) Step(ctx context.Context, in, out []Value, length int) error {
	if len(in) != len(st.session.Inputs) || len(out) != len(st.session.Outputs) {
		return st.session.Run(ctx, in, out) // reports the mistake
	}
	other := 1 - st.current
	next := make([]Value, len(st.slots))
	defer func() { // the state's own tensors must not leak out to the caller
		for i := range st.slots {
			in[st.slots[i].in], out[st.slots[i].out] = nil, nil
		}
		Free(next...)
	}()
	for i := range st.slots {
		sl := &st.slots[i]
		sl.reserve(other, length)
		var err error
		if next[i], err = sl.tensor(other, st.axis, length); err != nil {
			return err
		}
		in[sl.in], out[sl.out] = sl.past, next[i]
	}
	if err := st.session.Run(ctx, in, out); err != nil {
		return err
	}
	for i := range st.slots {
		st.slots[i].past, next[i] = next[i], st.slots[i].past
	}
	st.current, st.length = other, length
	return nil
}

// Reset empties the state: length 0 and all fixed tensors zero.
func (st *State) Reset() error {
	for i := range st.slots {
		if sl := &st.slots[i]; !sl.grows {
			clear(sl.buf[st.current])
		}
	}
	return st.setLength(0)
}

// setLength points the past tensors at the current buffers.
func (st *State) setLength(length int) error {
	st.length = length
	for i := range st.slots {
		sl := &st.slots[i]
		v, err := sl.tensor(st.current, st.axis, length)
		if err != nil {
			return err
		}
		Free(sl.past)
		sl.past = v
	}
	return nil
}

// Past returns the tensor that the next run will read for a state input. Writing
// to its Data sets a starting value. It belongs to the state and is only valid
// until the next Step.
func (st *State) Past(input string) (Value, error) {
	k := st.session.Input(input)
	for i := range st.slots {
		if st.slots[i].in == k {
			return st.slots[i].past, nil
		}
	}
	return nil, fmt.Errorf("ort: %s has no state input %q", st.session.name, input)
}

// CopyFrom makes this state equal to another one of the same session, for example
// to start again from a prepared voice.
func (st *State) CopyFrom(src *State) error {
	if st.session != src.session || len(st.slots) != len(src.slots) || st.axis != src.axis {
		return fmt.Errorf("ort: cannot copy the state of a different model")
	}
	for i := range st.slots {
		dst := &st.slots[i]
		dst.reserve(st.current, src.length)
		copy(dst.buf[st.current], src.used(&src.slots[i]))
	}
	return st.setLength(src.length)
}

// Close frees the state. Closing twice is fine, and so is closing nil.
func (st *State) Close() {
	if st == nil {
		return
	}
	for i := range st.slots {
		Free(st.slots[i].past)
		st.slots[i] = slot{}
	}
	st.slots = nil
}
