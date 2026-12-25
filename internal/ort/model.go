package ort

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	onnx "github.com/yalue/onnxruntime_go"
)

// IO describes one input or output of a model.
type IO struct {
	Name string
	Type DataType
	// Dims holds -1 where the size is only known when the model runs. It is nil
	// when the model does not say, and empty for a single number.
	Dims []int64
}

type modelInfo struct {
	inputs, outputs []IO
	metadata        map[string]string
}

// readModelInfo reads names, types and shapes straight from the .onnx file and
// skips the weights. onnxruntime_go can only do this by loading the whole model
// a second time, which costs seconds and gigabytes for the large ones.
func readModelInfo(path string) (*modelInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	p := &protoReader{f: f, buf: bufio.NewReaderSize(f, 1<<16)}
	m, err := p.model(st.Size())
	if err != nil {
		return nil, fmt.Errorf("%s is not a readable ONNX model: %w", path, err)
	}
	return m, nil
}

// protoReader walks protobuf messages in a file. Field numbers are from onnx.proto.
type protoReader struct {
	f   *os.File
	buf *bufio.Reader
	pos int64
}

var errProto = errors.New("damaged protobuf data")

func (p *protoReader) ReadByte() (byte, error) {
	b, err := p.buf.ReadByte()
	if err == nil {
		p.pos++
	}
	return b, err
}

func (p *protoReader) varint() (uint64, error) { return binary.ReadUvarint(p) }

func (p *protoReader) skip(n int64) error {
	if n < 0 {
		return errProto
	}
	p.pos += n
	if n <= int64(p.buf.Buffered()) {
		_, err := p.buf.Discard(int(n))
		return err
	}
	_, err := p.f.Seek(p.pos, io.SeekStart)
	p.buf.Reset(p.f)
	return err
}

func (p *protoReader) text(end int64) (string, error) {
	n := end - p.pos
	if n < 0 || n > 1<<24 { // real names and metadata are far shorter
		return "", errProto
	}
	b := make([]byte, n)
	_, err := io.ReadFull(p.buf, b)
	p.pos = end
	return string(b), err
}

// fields calls visit for each field of the message that stops at end. For a
// length-delimited field, v is the position where its contents end; for a number
// it is the value. What visit leaves unread is skipped.
func (p *protoReader) fields(end int64, visit func(field int, v int64) error) error {
	for p.pos < end {
		tag, err := p.varint()
		if err != nil {
			return err
		}
		var v, next int64
		switch tag & 7 {
		case 0:
			u, err := p.varint()
			if err != nil {
				return err
			}
			v, next = int64(u), p.pos
		case 1:
			next = p.pos + 8
		case 2:
			n, err := p.varint()
			if err != nil {
				return err
			}
			if n > uint64(end-p.pos) {
				return errProto
			}
			v = p.pos + int64(n)
			next = v
		case 5:
			next = p.pos + 4
		default:
			return errProto
		}
		if err := visit(int(tag>>3), v); err != nil {
			return err
		}
		if err := p.skip(next - p.pos); err != nil {
			return err
		}
	}
	if p.pos != end {
		return errProto
	}
	return nil
}

func (p *protoReader) model(end int64) (*modelInfo, error) {
	m := &modelInfo{metadata: map[string]string{}}
	hasGraph := false
	err := p.fields(end, func(field int, v int64) error {
		switch field {
		case 7: // graph
			hasGraph = true
			return p.graph(v, m)
		case 14: // metadata_props
			return p.property(v, m.metadata)
		}
		return nil
	})
	if err == nil && !hasGraph {
		err = errors.New("no graph")
	}
	return m, err
}

func (p *protoReader) property(end int64, into map[string]string) error {
	var key, value string
	err := p.fields(end, func(field int, v int64) (err error) {
		switch field {
		case 1:
			key, err = p.text(v)
		case 2:
			value, err = p.text(v)
		}
		return err
	})
	into[key] = value
	return err
}

func (p *protoReader) graph(end int64, m *modelInfo) error {
	weights := map[string]bool{}
	var inputs []IO
	err := p.fields(end, func(field int, v int64) error {
		switch field {
		case 5: // initializer
			return p.fields(v, func(field int, v int64) error {
				if field != 8 {
					return nil
				}
				name, err := p.text(v)
				weights[name] = true
				return err
			})
		case 11, 12: // input, output
			info, err := p.valueInfo(v)
			if field == 11 {
				inputs = append(inputs, info)
			} else {
				m.outputs = append(m.outputs, info)
			}
			return err
		}
		return nil
	})
	for _, in := range inputs { // older files list the weights as inputs too
		if !weights[in.Name] {
			m.inputs = append(m.inputs, in)
		}
	}
	return err
}

func (p *protoReader) valueInfo(end int64) (IO, error) {
	var info IO
	err := p.fields(end, func(field int, v int64) (err error) {
		switch field {
		case 1:
			info.Name, err = p.text(v)
		case 2: // type
			err = p.fields(v, func(field int, v int64) error {
				if field != 1 { // not a tensor
					return nil
				}
				return p.tensorType(v, &info)
			})
		}
		return err
	})
	return info, err
}

func (p *protoReader) tensorType(end int64, info *IO) error {
	return p.fields(end, func(field int, v int64) error {
		switch field {
		case 1:
			// ONNX and ONNX Runtime number the types alike up to 16 (bfloat16);
			// the app meets no others.
			if v < 0 || v > onnx.TensorElementDataTypeBFloat16 {
				v = onnx.TensorElementDataTypeUndefined
			}
			info.Type = DataType(v)
		case 2: // shape
			info.Dims = []int64{}
			return p.fields(v, func(field int, v int64) error {
				if field != 1 {
					return nil
				}
				size := int64(-1)
				err := p.fields(v, func(field int, v int64) error {
					if field == 1 {
						size = v
					}
					return nil
				})
				info.Dims = append(info.Dims, size)
				return err
			})
		}
		return nil
	})
}
