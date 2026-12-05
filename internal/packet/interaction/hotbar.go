package interaction

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	SyncChainsID      = 290
	SyncChainsMinSize = 1
	SyncChainsMaxSize = 1 << 20

	SwapFromType   = 14
	HotbarSwapRoot = 1

	maxChainUpdates = 128
	chainSize       = 60
	chainDataSize   = 61
	syncDataSize    = 165
	maxFieldLength  = 4096000
)

type HotbarSwap struct {
	ChainID    uint32
	TargetSlot int32
}

type SyncChains struct {
	HotbarSwaps []HotbarSwap
	payload     []byte
}

func (*SyncChains) ID() uint32 { return SyncChainsID }

func (p *SyncChains) Serialize() ([]byte, error) {
	return p.payload, nil
}

func (*SyncChains) Deserialize(payload []byte) (packet.Packet, error) {
	if len(payload) < SyncChainsMinSize || len(payload) > SyncChainsMaxSize {
		return nil, fmt.Errorf("invalid SyncInteractionChains size %d", len(payload))
	}
	r, _ := wire.NewReader(payload, 0)
	p := &SyncChains{payload: payload}
	if err := readChains(r, maxChainUpdates, 0, &p.HotbarSwaps); err != nil {
		return nil, err
	}
	if err := r.Finish(); err != nil {
		return nil, err
	}
	return p, nil
}

func readChains(list *wire.Reader, limit, depth int, swaps *[]HotbarSwap) error {
	count, err := list.VarInt(limit, "Interaction chains")
	if err != nil {
		return err
	}
	if depth > 16 || count > (len(list.Data)-list.Pos)/chainSize {
		return fmt.Errorf("invalid interaction chain list")
	}
	for range count {
		chain, err := wire.NewReader(list.Data[list.Pos:], chainSize)
		if err != nil {
			return err
		}
		if err := readChain(chain, depth, swaps); err != nil {
			return err
		}
		list.Pos += chain.Pos
	}
	return nil
}

func readChain(r *wire.Reader, depth int, swaps *[]HotbarSwap) error {
	names := [...]string{"Item in hand", "Utility item", "Tools item", "Forked chain", "Chain data", "New forks", "Interaction data"}
	for bit, name := range names {
		present, err := r.Field(32+bit*4, bit, name)
		if err != nil {
			return err
		}
		if !present {
			continue
		}
		switch bit {
		case 0, 1, 2:
			_, err = r.Bytes(maxFieldLength, name)
		case 3:
			err = skipForkedChainID(r)
		case 4:
			var data []byte
			data, err = r.Take(chainDataSize, name)
			if err == nil {
				if depth == 0 && r.Data[0]&8 == 0 && r.Data[13]&3 == 1 && r.Data[18] == SwapFromType {
					*swaps = append(*swaps, HotbarSwap{
						ChainID:    binary.LittleEndian.Uint32(r.Data[23:27]),
						TargetSlot: int32(binary.LittleEndian.Uint32(data[45:49])),
					})
				}
				if data[0]&8 != 0 {
					_, err = r.Bytes(maxFieldLength, "Hit detail")
				}
			}
		case 5:
			err = readChains(r, maxFieldLength, depth+1, swaps)
		case 6:
			err = skipInteractionData(r)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func skipForkedChainID(r *wire.Reader) error {
	for range 115 {
		data, err := r.Take(9, "Forked chain ID")
		if err != nil {
			return err
		}
		if data[0]&1 == 0 {
			return nil
		}
	}
	return fmt.Errorf("forked chain ID exceeds the protocol size limit")
}

func skipInteractionData(list *wire.Reader) error {
	count, err := list.VarInt(maxFieldLength, "Interaction data")
	if err != nil {
		return err
	}
	bits, err := list.Take((count+7)/8, "Interaction data presence bits")
	if err != nil {
		return err
	}
	for i := range count {
		if bits[i/8]&(1<<uint(i%8)) == 0 {
			continue
		}
		entry, err := wire.NewReader(list.Data[list.Pos:], syncDataSize)
		if err != nil {
			return err
		}
		for _, field := range [...]struct {
			offset, bit, width int
			name               string
		}{
			{157, 7, 5, "Fork counts"},
			{161, 8, 53, "Hit entities"},
		} {
			present, err := entry.Field(field.offset, field.bit, field.name)
			if err != nil {
				return err
			}
			if !present {
				continue
			}
			size, err := entry.VarInt(maxFieldLength, field.name)
			if err != nil {
				return err
			}
			if _, err := entry.Take(size*field.width, field.name); err != nil {
				return err
			}
		}
		list.Pos += entry.Pos
	}
	return nil
}

func FinishHotbarSwap(swap HotbarSwap, previousSlot int32) packet.Raw {
	w := wire.AppendWriter([]byte{1}, chainSize)
	w.Header()[13] = 1 // initial server response
	binary.LittleEndian.PutUint32(w.Header()[14:18], HotbarSwapRoot)
	w.Header()[18] = SwapFromType
	binary.LittleEndian.PutUint32(w.Header()[19:23], uint32(previousSlot))
	binary.LittleEndian.PutUint32(w.Header()[23:27], swap.ChainID)
	for i := range 7 {
		w.Field(32+i*4, i, i == 4)
	}
	data := make([]byte, chainDataSize)
	binary.LittleEndian.PutUint32(data[1:5], ^uint32(0)) // no target entity
	binary.LittleEndian.PutUint32(data[45:49], uint32(swap.TargetSlot))
	w.Data = append(w.Data, data...)
	w.Field(56, 6, true)
	w.Data = append(w.Data, 1, 1) // one present operation
	operation := wire.AppendWriter(w.Data, syncDataSize)
	binary.LittleEndian.PutUint32(operation.Header()[11:15], HotbarSwapRoot)
	binary.LittleEndian.PutUint32(operation.Header()[23:27], 1<<31) // no root entered
	binary.LittleEndian.PutUint32(operation.Header()[43:47], 1<<31) // no block placed
	binary.LittleEndian.PutUint32(operation.Header()[47:51], math.Float32bits(-1))
	binary.LittleEndian.PutUint32(operation.Header()[51:55], ^uint32(0)) // no chaining index
	binary.LittleEndian.PutUint32(operation.Header()[55:59], ^uint32(0)) // no flag index
	operation.Field(157, 7, false)
	operation.Field(161, 8, false)
	return packet.Raw{PacketID: SyncChainsID, Payload: operation.Data}
}
