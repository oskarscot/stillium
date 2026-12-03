// Package wire handles the offsets and length prefixes used by Hytale payloads.
package wire

import (
	"encoding/binary"
	"fmt"
	"unicode/utf8"
)

type Reader struct {
	Data  []byte
	Pos   int
	start int
}

func NewReader(data []byte, start int) (*Reader, error) {
	if len(data) < start {
		return nil, fmt.Errorf("payload has %d bytes, need at least %d", len(data), start)
	}
	return &Reader{Data: data, Pos: start, start: start}, nil
}

// Field validates a slot against the position reached in field order.
// A negative bit means a required field.
func (r *Reader) Field(slot, bit int, name string) (bool, error) {
	present := bit < 0 || r.Data[bit/8]&(1<<uint(bit%8)) != 0
	expected := int32(-1)
	if present {
		expected = int32(r.Pos - r.start)
	}
	offset := int32(binary.LittleEndian.Uint32(r.Data[slot : slot+4]))
	if offset != expected {
		return false, fmt.Errorf("%s: offset %d, expected %d", name, offset, expected)
	}
	return present, nil
}

func (r *Reader) Take(size int, name string) ([]byte, error) {
	if size > len(r.Data)-r.Pos {
		return nil, fmt.Errorf("%s: truncated field", name)
	}
	result := r.Data[r.Pos : r.Pos+size : r.Pos+size]
	r.Pos += size
	return result, nil
}

func (r *Reader) VarInt(max int, name string) (int, error) {
	value, size := binary.Uvarint(r.Data[r.Pos:])
	if size <= 0 || size > 5 || (size > 1 && r.Data[r.Pos+size-1] == 0) {
		return 0, fmt.Errorf("%s: invalid VarInt", name)
	}
	if value > uint64(max) {
		return 0, fmt.Errorf("%s: value %d exceeds %d", name, value, max)
	}
	r.Pos += size
	return int(value), nil
}

func (r *Reader) Bytes(max int, name string) ([]byte, error) {
	length, err := r.VarInt(max, name)
	if err != nil {
		return nil, err
	}
	return r.Take(length, name)
}

func (r *Reader) String(max int, name string) (string, error) {
	value, err := r.Bytes(max, name)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(value) {
		return "", fmt.Errorf("%s: invalid UTF-8", name)
	}
	return string(value), nil
}

func (r *Reader) OptionalString(slot, bit, max int, name string) (*string, error) {
	present, err := r.Field(slot, bit, name)
	if err != nil || !present {
		return nil, err
	}
	value, err := r.String(max, name)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func (r *Reader) Finish() error {
	if r.Pos != len(r.Data) {
		return fmt.Errorf("payload has %d trailing bytes", len(r.Data)-r.Pos)
	}
	return nil
}

type Writer struct {
	Data  []byte
	start int
	base  int
}

func NewWriter(start int) *Writer {
	return AppendWriter(nil, start)
}

// AppendWriter reserves a fixed block after an existing payload prefix.
func AppendWriter(data []byte, size int) *Writer {
	base := len(data)
	return &Writer{Data: append(data, make([]byte, size)...), start: base + size, base: base}
}

func (w *Writer) Header() []byte { return w.Data[w.base:w.start] }

func (w *Writer) Field(slot, bit int, present bool) {
	offset := ^uint32(0)
	if present {
		offset = uint32(len(w.Data) - w.start)
		if bit >= 0 {
			w.Header()[bit/8] |= 1 << uint(bit%8)
		}
	}
	binary.LittleEndian.PutUint32(w.Header()[slot:slot+4], offset)
}

func (w *Writer) VarInt(value, max int, name string) error {
	if value > max {
		return fmt.Errorf("%s: value %d exceeds %d", name, value, max)
	}
	w.Data = binary.AppendUvarint(w.Data, uint64(value))
	return nil
}

func (w *Writer) Bytes(value []byte, max int, name string) error {
	if err := w.VarInt(len(value), max, name); err != nil {
		return err
	}
	w.Data = append(w.Data, value...)
	return nil
}

func (w *Writer) String(value string, max int, name string) error {
	if !utf8.ValidString(value) {
		return fmt.Errorf("%s: invalid UTF-8", name)
	}
	return w.Bytes([]byte(value), max, name)
}

func (w *Writer) OptionalString(slot, bit, max int, name string, value *string) error {
	w.Field(slot, bit, value != nil)
	if value == nil {
		return nil
	}
	return w.String(*value, max, name)
}
