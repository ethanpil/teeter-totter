package qwen

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

// width is how many numbers the language model gets for each token and each frame.
const width = 2048

// table is a file with a row of numbers for every token. It has up to 600 MB, and
// a text needs a few hundred rows, so they are read one by one.
type table struct {
	file  *os.File
	start int64 // of the first row
	rows  int64
	size  int64 // bytes of a number: 4, or 2 for the upper half of a float32
	row   []byte
}

func openTable(name, kind string, shape ...int64) (*table, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	t := &table{file: f, rows: 1, size: 4}
	if kind == "<u2" {
		t.size = 2
	}
	for _, n := range shape[:len(shape)-1] {
		t.rows *= n
	}
	t.row = make([]byte, width*t.size)
	if t.start, err = readHeader(f, kind, shape); err != nil {
		return nil, errors.Join(fmt.Errorf("%s: %w", name, err), f.Close())
	}
	return t, nil
}

// readHeader reads the start of a file of NumPy, and returns its length. The files
// never change, so everything that is not as expected is an error.
func readHeader(r io.Reader, kind string, shape []int64) (int64, error) {
	var start [10]byte
	if _, err := io.ReadFull(r, start[:]); err != nil {
		return 0, err
	}
	if string(start[:8]) != "\x93NUMPY\x01\x00" {
		return 0, errors.New("not a table of NumPy")
	}
	text := make([]byte, binary.LittleEndian.Uint16(start[8:]))
	if _, err := io.ReadFull(r, text); err != nil {
		return 0, err
	}
	var sizes strings.Builder
	for i, n := range shape {
		if i > 0 {
			sizes.WriteByte(' ')
		}
		fmt.Fprintf(&sizes, "%d,", n)
	}
	size := sizes.String()
	if len(shape) > 1 {
		size = strings.TrimSuffix(size, ",")
	}
	want := fmt.Sprintf("{'descr': '%s', 'fortran_order': False, 'shape': (%s), }", kind, size)
	if got := strings.TrimSpace(string(text)); got != want {
		return 0, fmt.Errorf("the table is %s, want %s", got, want)
	}
	return int64(len(start) + len(text)), nil
}

// add adds a row to sum.
func (t *table) add(sum []float32, row int64) error {
	if row < 0 || row >= t.rows {
		return fmt.Errorf("%s has no row %d", t.file.Name(), row)
	}
	if _, err := t.file.ReadAt(t.row, t.start+row*int64(len(t.row))); err != nil {
		return err
	}
	if t.size == 2 {
		for i := range sum {
			sum[i] += math.Float32frombits(uint32(binary.LittleEndian.Uint16(t.row[2*i:])) << 16)
		}
		return nil
	}
	for i := range sum {
		sum[i] += math.Float32frombits(binary.LittleEndian.Uint32(t.row[4*i:]))
	}
	return nil
}

func (t *table) close() error {
	if t == nil {
		return nil
	}
	return t.file.Close()
}

// projection takes a row of the table for text to where the language model wants
// it. It is a small network of two layers.
type projection [2]layer

type layer struct{ weights, bias []float32 }

func readProjection(name string) (p projection, err error) {
	z, err := zip.OpenReader(name)
	if err != nil {
		return p, fmt.Errorf("%s: %w", name, err)
	}
	defer func() { err = errors.Join(err, z.Close()) }()
	for i := range p {
		if p[i].weights, err = readArray(z, fmt.Sprintf("fc%d_w.npy", i+1), width, width); err != nil {
			return p, fmt.Errorf("%s: %w", name, err)
		}
		if p[i].bias, err = readArray(z, fmt.Sprintf("fc%d_b.npy", i+1), width); err != nil {
			return p, fmt.Errorf("%s: %w", name, err)
		}
	}
	return p, nil
}

func readArray(z *zip.ReadCloser, name string, shape ...int64) ([]float32, error) {
	f, err := z.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close() // only read
	if _, err := readHeader(f, "<f4", shape); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	n := int64(1)
	for _, d := range shape {
		n *= d
	}
	b := make([]byte, 4*n)
	if _, err := io.ReadFull(f, b); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	out := make([]float32, n)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out, nil
}

func (p *projection) of(row []float32) []float32 {
	middle := p[0].of(row)
	for i, x := range middle {
		middle[i] = x / (1 + float32(math.Exp(-float64(x))))
	}
	return p[1].of(middle)
}

// of multiplies four numbers at a time, which takes a quarter of the time.
func (l *layer) of(x []float32) []float32 {
	out := make([]float32, len(l.bias))
	for i := range out {
		row := l.weights[i*len(x):][:len(x)]
		var a, b, c, d float32
		for k := 0; k+4 <= len(row) && k+4 <= len(x); k += 4 {
			r, v := row[k:k+4:k+4], x[k:k+4:k+4]
			a += r[0] * v[0]
			b += r[1] * v[1]
			c += r[2] * v[2]
			d += r[3] * v[3]
		}
		out[i] = a + b + c + d + l.bias[i]
	}
	return out
}
