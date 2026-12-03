package message

import (
	"encoding/binary"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	fixedSize = 40
	maxLength = 4096000
	maxDepth  = 32
)

type FormattedMessage struct {
	RawText       *string
	MessageID     *string
	Children      []*FormattedMessage
	Params        map[string]ParamValue
	MessageParams map[string]*FormattedMessage
	Color         *string
	Bold          *bool
	Italic        *bool
	Monospace     *bool
	Underlined    *bool
	Strikethrough *bool
	Link          *string
	MarkupEnabled bool
	Image         *FormattedMessageImage
}

type FormattedMessageImage struct {
	FilePath string
	Width    int32
	Height   int32
}

func boolByte(value bool) byte {
	if value {
		return 1
	}
	return 0
}

// AppendTo appends this message's wire representation to a packet payload.
func (m *FormattedMessage) AppendTo(dst []byte) ([]byte, error) {
	return m.appendTo(dst, 1)
}

func (m *FormattedMessage) appendTo(dst []byte, depth int) ([]byte, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("FormattedMessage exceeds nesting limit %d", maxDepth)
	}
	if m == nil {
		return nil, fmt.Errorf("nil nested FormattedMessage")
	}
	w := wire.AppendWriter(dst, fixedSize)
	header := w.Header()
	styles := [...]*bool{m.Bold, m.Italic, m.Monospace, m.Underlined, m.Strikethrough}
	for i, style := range styles {
		if style != nil {
			header[0] |= 1 << uint(i)
			header[i+2] = boolByte(*style)
		}
	}
	header[7] = boolByte(m.MarkupEnabled)

	if err := w.OptionalString(8, 5, maxLength, "RawText", m.RawText); err != nil {
		return nil, err
	}
	if err := w.OptionalString(12, 6, maxLength, "MessageID", m.MessageID); err != nil {
		return nil, err
	}

	w.Field(16, 7, m.Children != nil)
	if m.Children != nil {
		if err := w.VarInt(len(m.Children), maxLength, "Children"); err != nil {
			return nil, err
		}
		for _, child := range m.Children {
			var err error
			w.Data, err = child.appendTo(w.Data, depth+1)
			if err != nil {
				return nil, err
			}
		}
	}

	w.Field(20, 8, m.Params != nil)
	if m.Params != nil {
		if err := w.VarInt(len(m.Params), maxLength, "Params"); err != nil {
			return nil, err
		}
		for _, key := range slices.Sorted(maps.Keys(m.Params)) {
			if depth == maxDepth {
				return nil, fmt.Errorf("ParamValue exceeds nesting limit %d", maxDepth)
			}
			value := m.Params[key]
			goValue := reflect.ValueOf(value)
			if !goValue.IsValid() || (goValue.Kind() == reflect.Pointer && goValue.IsNil()) {
				return nil, fmt.Errorf("Params contains a nil value")
			}
			if err := w.String(key, maxLength, "Params key"); err != nil {
				return nil, err
			}
			if err := value.appendTo(w); err != nil {
				return nil, err
			}
		}
	}

	w.Field(24, 9, m.MessageParams != nil)
	if m.MessageParams != nil {
		if err := w.VarInt(len(m.MessageParams), maxLength, "MessageParams"); err != nil {
			return nil, err
		}
		for _, key := range slices.Sorted(maps.Keys(m.MessageParams)) {
			if err := w.String(key, maxLength, "MessageParams key"); err != nil {
				return nil, err
			}
			var err error
			w.Data, err = m.MessageParams[key].appendTo(w.Data, depth+1)
			if err != nil {
				return nil, err
			}
		}
	}

	if err := w.OptionalString(28, 10, maxLength, "Color", m.Color); err != nil {
		return nil, err
	}
	if err := w.OptionalString(32, 11, maxLength, "Link", m.Link); err != nil {
		return nil, err
	}
	w.Field(36, 12, m.Image != nil)
	if m.Image != nil {
		w.Data = binary.LittleEndian.AppendUint32(w.Data, uint32(m.Image.Width))
		w.Data = binary.LittleEndian.AppendUint32(w.Data, uint32(m.Image.Height))
		if err := w.String(m.Image.FilePath, maxLength, "Image.FilePath"); err != nil {
			return nil, err
		}
	}
	return w.Data, nil
}

// Decode parses one message and reports how many payload bytes it consumed.
func Decode(payload []byte) (*FormattedMessage, int, error) {
	return decode(payload, 1)
}

func decode(payload []byte, depth int) (*FormattedMessage, int, error) {
	if depth > maxDepth {
		return nil, 0, fmt.Errorf("FormattedMessage exceeds nesting limit %d", maxDepth)
	}
	r, err := wire.NewReader(payload, fixedSize)
	if err != nil {
		return nil, 0, err
	}
	m := &FormattedMessage{MarkupEnabled: payload[7] != 0}
	styles := [...]**bool{&m.Bold, &m.Italic, &m.Monospace, &m.Underlined, &m.Strikethrough}
	for i, style := range styles {
		if payload[0]&(1<<uint(i)) != 0 {
			value := payload[i+2] != 0
			*style = &value
		}
	}

	m.RawText, err = r.OptionalString(8, 5, maxLength, "RawText")
	if err != nil {
		return nil, 0, err
	}
	m.MessageID, err = r.OptionalString(12, 6, maxLength, "MessageID")
	if err != nil {
		return nil, 0, err
	}
	present, err := r.Field(16, 7, "Children")
	if err != nil {
		return nil, 0, err
	}
	if present {
		count, err := readCount(r, fixedSize, "Children")
		if err != nil {
			return nil, 0, err
		}
		m.Children = make([]*FormattedMessage, count)
		for i := range m.Children {
			m.Children[i], err = readNested(r, depth+1)
			if err != nil {
				return nil, 0, err
			}
		}
	}
	m.Params, err = readMap(r, 20, 8, 3, depth+1, "Params", readParam)
	if err != nil {
		return nil, 0, err
	}
	m.MessageParams, err = readMap(r, 24, 9, 1+fixedSize, depth+1, "MessageParams", readNested)
	if err != nil {
		return nil, 0, err
	}
	m.Color, err = r.OptionalString(28, 10, maxLength, "Color")
	if err != nil {
		return nil, 0, err
	}
	m.Link, err = r.OptionalString(32, 11, maxLength, "Link")
	if err != nil {
		return nil, 0, err
	}
	present, err = r.Field(36, 12, "Image")
	if err != nil {
		return nil, 0, err
	}
	if present {
		size, err := r.Take(8, "Image")
		if err != nil {
			return nil, 0, err
		}
		path, err := r.String(maxLength, "Image.FilePath")
		if err != nil {
			return nil, 0, err
		}
		m.Image = &FormattedMessageImage{
			FilePath: path,
			Width:    int32(binary.LittleEndian.Uint32(size[:4])),
			Height:   int32(binary.LittleEndian.Uint32(size[4:])),
		}
	}
	return m, r.Pos, nil
}

func readNested(r *wire.Reader, depth int) (*FormattedMessage, error) {
	nested, size, err := decode(r.Data[r.Pos:], depth)
	if err != nil {
		return nil, err
	}
	r.Pos += size
	return nested, nil
}

func readCount(r *wire.Reader, minSize int, name string) (int, error) {
	count, err := r.VarInt(maxLength, name)
	if err != nil {
		return 0, err
	}
	if count > (len(r.Data)-r.Pos)/minSize {
		return 0, fmt.Errorf("%s: truncated collection of %d values", name, count)
	}
	return count, nil
}

func readMap[T any](r *wire.Reader, slot, bit, minSize, depth int, name string, readValue func(*wire.Reader, int) (T, error)) (map[string]T, error) {
	present, err := r.Field(slot, bit, name)
	if err != nil || !present {
		return nil, err
	}
	count, err := readCount(r, minSize, name)
	if err != nil {
		return nil, err
	}
	result := make(map[string]T)
	for range count {
		key, err := r.String(maxLength, name+" key")
		if err != nil {
			return nil, err
		}
		if _, duplicate := result[key]; duplicate {
			return nil, fmt.Errorf("%s: duplicate key", name)
		}
		result[key], err = readValue(r, depth)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}
