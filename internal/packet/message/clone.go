package message

func cloneMessage(source *FormattedMessage) *FormattedMessage {
	return cloneTree(source, make(map[*FormattedMessage]*FormattedMessage))
}

func cloneTree(source *FormattedMessage, copied map[*FormattedMessage]*FormattedMessage) *FormattedMessage {
	if source == nil {
		return nil
	}
	if existing := copied[source]; existing != nil {
		return existing
	}
	result := *source
	copied[source] = &result

	result.RawText = clonePointer(source.RawText)
	result.MessageID = clonePointer(source.MessageID)
	result.Color = clonePointer(source.Color)
	result.Bold = clonePointer(source.Bold)
	result.Italic = clonePointer(source.Italic)
	result.Monospace = clonePointer(source.Monospace)
	result.Underlined = clonePointer(source.Underlined)
	result.Strikethrough = clonePointer(source.Strikethrough)
	result.Link = clonePointer(source.Link)
	result.Image = clonePointer(source.Image)

	if source.Children != nil {
		result.Children = make([]*FormattedMessage, len(source.Children))
		for i, child := range source.Children {
			result.Children[i] = cloneTree(child, copied)
		}
	}
	if source.Params != nil {
		result.Params = make(map[string]ParamValue, len(source.Params))
		for name, param := range source.Params {
			result.Params[name] = cloneParam(param)
		}
	}
	if source.MessageParams != nil {
		result.MessageParams = make(map[string]*FormattedMessage, len(source.MessageParams))
		for name, param := range source.MessageParams {
			result.MessageParams[name] = cloneTree(param, copied)
		}
	}
	return &result
}

func cloneParam(param ParamValue) ParamValue {
	switch value := param.(type) {
	case StringParamValue:
		return StringParamValue{Value: clonePointer(value.Value)}
	case *StringParamValue:
		if value != nil {
			return &StringParamValue{Value: clonePointer(value.Value)}
		}
	case *BoolParamValue:
		return clonePointer(value)
	case *DoubleParamValue:
		return clonePointer(value)
	case *IntParamValue:
		return clonePointer(value)
	case *LongParamValue:
		return clonePointer(value)
	}
	return param
}

func clonePointer[T any](source *T) *T {
	if source == nil {
		return nil
	}
	value := *source
	return &value
}
