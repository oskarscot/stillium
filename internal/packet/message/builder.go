package message

import "strings"

// Text creates a message containing literal text.
func Text(value string) FormattedMessage {
	return FormattedMessage{RawText: &value}
}

// Translation creates a message referencing a client translation key.
func Translation(key string) FormattedMessage {
	return FormattedMessage{MessageID: &key}
}

// Builder composes a FormattedMessage. Its zero value is ready to use.
type Builder struct {
	message FormattedMessage
}

func NewBuilder() *Builder {
	return &Builder{}
}

func (b *Builder) Text(value string) *Builder {
	b.message.RawText = &value
	b.message.MessageID = nil
	return b
}

func (b *Builder) Translation(key string) *Builder {
	b.message.MessageID = &key
	b.message.RawText = nil
	return b
}

// Append adds child messages in display order.
func (b *Builder) Append(children ...FormattedMessage) *Builder {
	for _, child := range children {
		b.message.Children = append(b.message.Children, cloneMessage(&child))
	}
	return b
}

func (b *Builder) AppendText(value string) *Builder {
	child := Text(value)
	b.message.Children = append(b.message.Children, &child)
	return b
}

func (b *Builder) AppendBuilder(configure func(*Builder)) *Builder {
	child := NewBuilder()
	configure(child)
	return b.Append(child.message)
}

// Param sets a scalar translation parameter, replacing any message parameter under the same name.
func (b *Builder) Param(name string, value ParamValue) *Builder {
	if b.message.Params == nil {
		b.message.Params = make(map[string]ParamValue)
	}
	b.message.Params[name] = cloneParam(value)
	delete(b.message.MessageParams, name)
	return b
}

func (b *Builder) TextParam(name, value string) *Builder {
	return b.Param(name, StringParamValue{Value: &value})
}

func (b *Builder) BoolParam(name string, value bool) *Builder {
	return b.Param(name, BoolParamValue(value))
}

func (b *Builder) DoubleParam(name string, value float64) *Builder {
	return b.Param(name, DoubleParamValue(value))
}

func (b *Builder) IntParam(name string, value int32) *Builder {
	return b.Param(name, IntParamValue(value))
}

func (b *Builder) LongParam(name string, value int64) *Builder {
	return b.Param(name, LongParamValue(value))
}

// MessageParam sets a formatted translation parameter, replacing any scalar parameter under the same name.
func (b *Builder) MessageParam(name string, value FormattedMessage) *Builder {
	if b.message.MessageParams == nil {
		b.message.MessageParams = make(map[string]*FormattedMessage)
	}
	b.message.MessageParams[name] = cloneMessage(&value)
	delete(b.message.Params, name)
	return b
}

func (b *Builder) Color(value string) *Builder {
	b.message.Color = &value
	return b
}

func (b *Builder) Bold(value bool) *Builder {
	b.message.Bold = &value
	return b
}

func (b *Builder) Italic(value bool) *Builder {
	b.message.Italic = &value
	return b
}

func (b *Builder) Monospace(value bool) *Builder {
	b.message.Monospace = &value
	return b
}

func (b *Builder) Underlined(value bool) *Builder {
	b.message.Underlined = &value
	return b
}

func (b *Builder) Strikethrough(value bool) *Builder {
	b.message.Strikethrough = &value
	return b
}

func (b *Builder) Link(value string) *Builder {
	b.message.Link = &value
	return b
}

func (b *Builder) MarkupEnabled(value bool) *Builder {
	b.message.MarkupEnabled = value
	return b
}

func (b *Builder) Image(path string, width, height int32) *Builder {
	b.message.Image = &FormattedMessageImage{FilePath: path, Width: width, Height: height}
	return b
}

// Build returns an independent snapshot of the builder's message.
func (b *Builder) Build() FormattedMessage {
	return *cloneMessage(&b.message)
}

// ToBuilder starts a builder from an independent copy of m.
func (m FormattedMessage) ToBuilder() *Builder {
	return &Builder{message: *cloneMessage(&m)}
}

// PlainText returns the text of the node and its children in display order.
// It uses translation keys as a fallback and leaves parameter substitution to the client.
func (m FormattedMessage) PlainText() string {
	var text strings.Builder
	appendPlainText(&text, &m, make(map[*FormattedMessage]bool))
	return text.String()
}

func appendPlainText(text *strings.Builder, m *FormattedMessage, visited map[*FormattedMessage]bool) {
	if m == nil || visited[m] {
		return
	}
	visited[m] = true
	if m.RawText != nil {
		text.WriteString(*m.RawText)
	} else if m.MessageID != nil {
		text.WriteString(*m.MessageID)
	}
	for _, child := range m.Children {
		appendPlainText(text, child, visited)
	}
	delete(visited, m)
}
