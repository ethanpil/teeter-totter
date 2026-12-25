package ort

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"unsafe"

	onnx "github.com/yalue/onnxruntime_go"
)

type (
	// Value is a tensor. Every Value must be destroyed; see Free.
	Value = onnx.Value
	// DataType is the type of a tensor's elements.
	DataType = onnx.TensorElementDataType
	// Element is a Go type that tensors can hold. Half-precision numbers have no
	// Go type; use FloatTensor and Floats for them.
	Element = onnx.TensorData
)

const (
	Float32 DataType = onnx.TensorElementDataTypeFloat
	Float16 DataType = onnx.TensorElementDataTypeFloat16
	Float64 DataType = onnx.TensorElementDataTypeDouble
	Int64   DataType = onnx.TensorElementDataTypeInt64
	Int32   DataType = onnx.TensorElementDataTypeInt32
	Int16   DataType = onnx.TensorElementDataTypeInt16
	Int8    DataType = onnx.TensorElementDataTypeInt8
	Uint8   DataType = onnx.TensorElementDataTypeUint8
	Bool    DataType = onnx.TensorElementDataTypeBool
)

// elementSize returns the bytes per element, or 0 for types the app does not use.
func elementSize(t DataType) int {
	switch t {
	case Float64, Int64:
		return 8
	case Float32, Int32:
		return 4
	case Float16, Int16:
		return 2
	case Int8, Uint8, Bool:
		return 1
	}
	return 0
}

// Tensor makes a tensor over data, which is shared and not copied: it must not
// change during a run. No shape means a single number.
func Tensor[T Element](data []T, shape ...int64) (Value, error) {
	if len(shape) == 0 {
		if len(data) != 1 {
			return nil, fmt.Errorf("ort: a single number needs exactly one element, got %d", len(data))
		}
		v, err := onnx.NewScalar(data[0])
		return checked(v, err)
	}
	if n := elements(shape); n != int64(len(data)) {
		return nil, fmt.Errorf("ort: shape %v needs %d elements, got %d", shape, n, len(data))
	}
	v, err := onnx.NewTensor(onnx.Shape(shape), data)
	return checked(v, err)
}

// FloatTensor makes a tensor of type t (Float32 or Float16) from ordinary floats,
// so that one engine can run both the full and the half-precision model file.
func FloatTensor(t DataType, data []float32, shape ...int64) (Value, error) {
	switch t {
	case Float32:
		return Tensor(data, shape...)
	case Float16:
		if n := elements(shape); n != int64(len(data)) {
			return nil, fmt.Errorf("ort: shape %v needs %d elements, got %d", shape, n, len(data))
		}
		v, err := Empty(Float16, shape...)
		if err != nil {
			return nil, err
		}
		EncodeFloat16(view[uint16](v.(*onnx.CustomDataTensor).GetData()), data)
		return v, nil
	}
	return nil, fmt.Errorf("ort: %v is not a float type", t)
}

// Empty makes a tensor filled with zeros, for example to receive an output whose
// size is known. A Float16 output has to be allocated this way: onnxruntime_go
// 1.32.1 miscounts its bytes when it allocates one itself.
func Empty(t DataType, shape ...int64) (Value, error) {
	n := elements(shape)
	if n < 0 {
		return nil, fmt.Errorf("ort: bad shape %v", shape)
	}
	if len(shape) == 0 {
		return emptyScalar(t)
	}
	size := elementSize(t)
	if size == 0 {
		return nil, fmt.Errorf("ort: unsupported type %v", t)
	}
	return overBytes(t, make([]byte, max(1, n*int64(size))), shape)
}

func emptyScalar(t DataType) (Value, error) {
	switch t {
	case Float32:
		return Tensor([]float32{0})
	case Float64:
		return Tensor([]float64{0})
	case Int64:
		return Tensor([]int64{0})
	case Int32:
		return Tensor([]int32{0})
	case Bool:
		return Tensor([]bool{false})
	}
	return nil, fmt.Errorf("ort: a single %v is not supported", t)
}

// overBytes makes a tensor over the start of buf, which must not be empty.
func overBytes(t DataType, buf []byte, shape []int64) (Value, error) {
	v, err := onnx.NewCustomDataTensor(onnx.Shape(shape), buf, t)
	return checked(v, err)
}

// checked turns a typed nil pointer into a plain nil when there is an error.
func checked[P Value](v P, err error) (Value, error) {
	if err != nil {
		return nil, err
	}
	return v, nil
}

// elements returns -1 when the shape is invalid or absurdly large.
func elements(shape []int64) int64 {
	n := int64(1)
	for _, d := range shape {
		if d < 0 || (d > 0 && n > math.MaxInt32*8/d) {
			return -1
		}
		n *= d
	}
	return n
}

// Data returns the elements of a tensor without copying. The slice is valid
// until the tensor is destroyed.
func Data[T Element](v Value) ([]T, error) {
	switch v := v.(type) {
	case *onnx.Tensor[T]:
		return v.GetData(), nil
	case *onnx.Scalar[T]:
		return []T{v.GetData()}, nil
	case *onnx.CustomDataTensor:
		if v.DataType() == onnx.GetTensorElementDataType[T]() {
			return view[T](v.GetData())[:elements(v.GetShape())], nil
		}
	}
	return nil, fmt.Errorf("ort: want %v, got %s", reflect.TypeFor[T](), describe(v))
}

// Floats returns the elements of a Float32, Float16 or Float64 tensor. Only
// Float32 data is shared with the tensor; the others are converted.
func Floats(v Value) ([]float32, error) {
	if v == nil {
		return nil, fmt.Errorf("ort: want floats, got nothing")
	}
	switch DataType(v.DataType()) {
	case Float32:
		return Data[float32](v)
	case Float64:
		d, err := Data[float64](v)
		out := make([]float32, len(d))
		for i, x := range d {
			out[i] = float32(x)
		}
		return out, err
	case Float16:
		if c, ok := v.(*onnx.CustomDataTensor); ok {
			out := make([]float32, elements(c.GetShape()))
			DecodeFloat16(out, view[uint16](c.GetData()))
			return out, nil
		}
	}
	return nil, fmt.Errorf("ort: want floats, got %s", describe(v))
}

func describe(v Value) string {
	if v == nil {
		return "nothing"
	}
	return fmt.Sprintf("%v %v", DataType(v.DataType()), v.GetShape())
}

// view reinterprets bytes. Go aligns every buffer made here well enough: a block
// whose size is a multiple of 2, 4 or 8 is aligned to that.
func view[T Element](b []byte) []T {
	var zero T
	n := len(b) / int(unsafe.Sizeof(zero))
	if n == 0 {
		return nil
	}
	return unsafe.Slice((*T)(unsafe.Pointer(&b[0])), n)
}

// Free destroys tensors. Nil entries are skipped, and the slice is cleared so
// that nothing is destroyed twice.
func Free(values ...Value) {
	for _, v := range values {
		if v != nil {
			v.Destroy() // always nil in onnxruntime_go
		}
	}
	clear(values)
}

// unknown reports whether dims leaves a size open.
func unknown(dims []int64) bool { return dims == nil || slices.Contains(dims, -1) }
