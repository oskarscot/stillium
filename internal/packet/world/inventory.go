package world

import (
	"encoding/binary"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	UpdatePlayerInventoryID = 170
	SetActiveSlotID         = 177
)

func EmptyInventory() (packet.Raw, error) {
	w := wire.NewWriter(33)
	// storage, armor, hotbar, utility, tools, backpack, abilities, and rune bag
	for i, capacity := range [...]uint16{36, 4, 9, 4, 23, 0, 6, 50} {
		w.Field(1+i*4, i, true)
		w.Data = append(w.Data, 1)
		w.Data = binary.LittleEndian.AppendUint16(w.Data, capacity)
		w.Data = append(w.Data, 0) // empty item map
	}
	payload, err := wire.Compress(w.Data, 1024)
	if err != nil {
		return packet.Raw{}, err
	}
	return packet.Raw{PacketID: UpdatePlayerInventoryID, Payload: payload}, nil
}

func ActiveSlot(section, slot int32) packet.Raw {
	data := binary.LittleEndian.AppendUint32(nil, uint32(section))
	data = binary.LittleEndian.AppendUint32(data, uint32(slot))
	return packet.Raw{PacketID: SetActiveSlotID, Payload: data}
}
