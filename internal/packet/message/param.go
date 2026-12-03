package message

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

type ParamValue interface {
	appendTo(*wire.Writer) error
}

type StringParamValue struct{ Value *string }
type BoolParamValue bool
type DoubleParamValue float64
type IntParamValue int32
type LongParamValue int64

func (p StringParamValue) appendTo(w *wire.Writer) error {
	w.Data = append(w.Data, 0, boolByte(p.Value != nil))
	if p.Value != nil {
		return w.String(*p.Value, maxLength, "StringParamValue")
	}
	return nil
}

func (p BoolParamValue) appendTo(w *wire.Writer) error {
	w.Data = append(w.Data, 1, boolByte(bool(p)))
	return nil
}

func (p DoubleParamValue) appendTo(w *wire.Writer) error {
	w.Data = binary.LittleEndian.AppendUint64(append(w.Data, 2), math.Float64bits(float64(p)))
	return nil
}

func (p IntParamValue) appendTo(w *wire.Writer) error {
	w.Data = binary.LittleEndian.AppendUint32(append(w.Data, 3), uint32(p))
	return nil
}

func (p LongParamValue) appendTo(w *wire.Writer) error {
	w.Data = binary.LittleEndian.AppendUint64(append(w.Data, 4), uint64(p))
	return nil
}

func readParam(r *wire.Reader, depth int) (ParamValue, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("ParamValue exceeds nesting limit %d", maxDepth)
	}
	kind, err := r.VarInt(4, "ParamValue.Type")
	if err != nil {
		return nil, err
	}
	width := [...]int{1, 1, 8, 4, 8}
	data, err := r.Take(width[kind], "ParamValue")
	if err != nil {
		return nil, err
	}
	switch kind {
	case 0:
		if data[0]&1 == 0 {
			return StringParamValue{}, nil
		}
		value, err := r.String(maxLength, "StringParamValue")
		if err != nil {
			return nil, err
		}
		return StringParamValue{Value: &value}, nil
	case 1:
		return BoolParamValue(data[0] != 0), nil
	case 2:
		return DoubleParamValue(math.Float64frombits(binary.LittleEndian.Uint64(data))), nil
	case 3:
		return IntParamValue(binary.LittleEndian.Uint32(data)), nil
	default:
		return LongParamValue(binary.LittleEndian.Uint64(data)), nil
	}
}
