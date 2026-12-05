package wire

import (
	"bytes"
	"fmt"
	"io"
	"sync"

	"github.com/klauspost/compress/zstd"
)

var zstdEncoder = sync.OnceValues(func() (*zstd.Encoder, error) {
	// the Hytale client requires the uncompressed size in the Zstandard frame header
	return zstd.NewWriter(nil, zstd.WithSingleSegment(true))
})

func Compress(data []byte, maxSize int) ([]byte, error) {
	if len(data) > maxSize {
		return nil, fmt.Errorf("payload exceeds %d bytes", maxSize)
	}
	encoder, err := zstdEncoder()
	if err != nil {
		return nil, fmt.Errorf("create Zstandard encoder: %w", err)
	}
	payload := encoder.EncodeAll(data, nil)
	if len(payload) > maxSize {
		return nil, fmt.Errorf("compressed payload exceeds %d bytes", maxSize)
	}
	return payload, nil
}

func Decompress(payload []byte, minSize, maxSize int) ([]byte, error) {
	if len(payload) > maxSize {
		return nil, fmt.Errorf("compressed payload exceeds %d bytes", maxSize)
	}
	var header zstd.Header
	if err := header.Decode(payload); err != nil {
		return nil, fmt.Errorf("read Zstandard frame header: %w", err)
	}
	if !header.HasFCS || header.FrameContentSize < uint64(minSize) || header.FrameContentSize > uint64(maxSize) {
		return nil, fmt.Errorf("Zstandard frame has an invalid uncompressed size")
	}

	windowLimit := uint64(max(maxSize, zstd.MinWindowSize))
	decoder, err := zstd.NewReader(
		bytes.NewReader(payload),
		zstd.WithDecoderConcurrency(1),
		zstd.WithDecoderMaxMemory(windowLimit),
		zstd.WithDecoderMaxWindow(windowLimit),
	)
	if err != nil {
		return nil, fmt.Errorf("create Zstandard decoder: %w", err)
	}
	defer decoder.Close()

	raw, err := io.ReadAll(io.LimitReader(decoder, int64(header.FrameContentSize)+1))
	if err != nil {
		return nil, fmt.Errorf("decompress payload: %w", err)
	}
	if uint64(len(raw)) != header.FrameContentSize {
		return nil, fmt.Errorf("uncompressed payload size does not match frame")
	}
	return raw, nil
}
