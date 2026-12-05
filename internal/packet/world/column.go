package world

import (
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	ChunkBits  = 5
	ChunkWidth = 1 << ChunkBits
	ColumnArea = ChunkWidth * ChunkWidth

	SetChunkID        = 131
	SetColumnID       = 138
	SetAbsentChunksID = 181
	maxChunkPayload   = 12288040
)

func SetColumn(x, z int32, heights [ColumnArea]int32, tint []byte) (packet.Raw, error) {
	w := wire.NewWriter(8 + ColumnArea*4)
	binary.LittleEndian.PutUint32(w.Data[0:4], uint32(x))
	binary.LittleEndian.PutUint32(w.Data[4:8], uint32(z))
	for i, height := range heights {
		binary.LittleEndian.PutUint32(w.Data[8+i*4:], uint32(height))
	}
	if err := w.Bytes(tint, 4096000, "Tintmap"); err != nil {
		return packet.Raw{}, err
	}
	return compressed(SetColumnID, w.Data)
}

func SetChunk(x, y, z int32, data []byte) (packet.Raw, error) {
	w := wire.NewWriter(25)
	binary.LittleEndian.PutUint32(w.Data[1:5], uint32(x))
	binary.LittleEndian.PutUint32(w.Data[5:9], uint32(y))
	binary.LittleEndian.PutUint32(w.Data[9:13], uint32(z))
	w.Field(13, 0, false)
	w.Field(17, 1, false)
	w.Field(21, 2, data != nil)
	if data != nil {
		if err := w.Bytes(data, 4096000, "Block section"); err != nil {
			return packet.Raw{}, err
		}
	}
	return compressed(SetChunkID, w.Data)
}

func SetAbsentChunk(x, y, z int32) (packet.Raw, error) {
	var data [14]byte
	data[0], data[9] = 1, 1 // a list of one absent section
	binary.LittleEndian.PutUint32(data[1:5], uint32(x))
	binary.LittleEndian.PutUint32(data[5:9], uint32(z))
	binary.LittleEndian.PutUint32(data[10:14], uint32(y))
	return compressed(SetAbsentChunksID, data[:])
}

func compressed(id uint32, data []byte) (packet.Raw, error) {
	payload, err := wire.Compress(data, maxChunkPayload)
	if err != nil {
		return packet.Raw{}, fmt.Errorf("encode world packet %d: %w", id, err)
	}
	return packet.Raw{PacketID: id, Payload: payload}, nil
}

type BlockSection [ColumnArea * ChunkWidth]uint32

// stores a world position in this section using its local coordinates
func (s *BlockSection) SetBlock(x, y, z int32, id uint32) {
	const mask = ChunkWidth - 1
	index := (y&mask)*ColumnArea + (z&mask)*ChunkWidth + (x & mask)
	s[index] = id
}

func (s *BlockSection) Encode() []byte {
	type paletteEntry struct {
		blockID uint32
		count   uint16
	}
	ids := make(map[uint32]uint16)
	var palette []paletteEntry
	if slices.Contains(s[:], 0) {
		ids[0] = 0
		palette = append(palette, paletteEntry{blockID: 0})
	}
	indices := make([]uint16, len(s))
	for i, blockID := range s {
		id, found := ids[blockID]
		if !found {
			id = uint16(len(palette))
			ids[blockID] = id
			palette = append(palette, paletteEntry{blockID: blockID})
		}
		palette[id].count++
		indices[i] = id
	}

	const (
		halfBytePalette = 1
		bytePalette     = 2
		shortPalette    = 3
	)
	format := byte(halfBytePalette)
	switch {
	case len(palette) > 256:
		format = shortPalette
	case len(palette) > 16:
		format = bytePalette
	}

	raw := binary.LittleEndian.AppendUint16([]byte{format}, uint16(len(palette)))
	for id, entry := range palette {
		if format == shortPalette {
			raw = binary.LittleEndian.AppendUint16(raw, uint16(id))
		} else {
			raw = append(raw, byte(id))
		}
		raw = binary.LittleEndian.AppendUint32(raw, entry.blockID)
		raw = binary.LittleEndian.AppendUint16(raw, entry.count)
	}

	switch format {
	case halfBytePalette:
		for i := 0; i < len(indices); i += 2 {
			// the Hytale client stores the even index in the high nibble
			raw = append(raw, byte(indices[i]<<4|indices[i+1]))
		}
	case bytePalette:
		for _, id := range indices {
			raw = append(raw, byte(id))
		}
	case shortPalette:
		for _, id := range indices {
			raw = binary.LittleEndian.AppendUint16(raw, id)
		}
	}
	return append(raw, 0, 0) // empty filler and rotation palettes
}

// selects one tint for every position in a chunk column
func UniformTintmap(rgb uint32) []byte {
	const paletteSize = ColumnArea * 10 / 8
	tint := binary.LittleEndian.AppendUint16(nil, 1)
	tint = binary.LittleEndian.AppendUint32(tint, rgb)
	tint = binary.LittleEndian.AppendUint32(tint, paletteSize)
	return append(tint, make([]byte, paletteSize)...)
}
