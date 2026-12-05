package world

import (
	"encoding/binary"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	UpdatePlayerInventoryID = 170
	SetActiveSlotID         = 177
	SetActiveSlotSize       = 8
	HotbarSectionID         = -1
	HotbarSize              = 9
)

func EmptyInventory() (packet.Raw, error) {
	w := wire.NewWriter(33)
	// storage, armor, hotbar, utility, tools, backpack, abilities, and rune bag
	for i, capacity := range [...]uint16{36, 4, HotbarSize, 4, 23, 0, 6, 50} {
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

type ActiveSlot struct {
	Section int32
	Slot    int32
}

func (*ActiveSlot) ID() uint32 { return SetActiveSlotID }

func (p *ActiveSlot) Serialize() ([]byte, error) {
	data := binary.LittleEndian.AppendUint32(nil, uint32(p.Section))
	return binary.LittleEndian.AppendUint32(data, uint32(p.Slot)), nil
}

func (*ActiveSlot) Deserialize(data []byte) (packet.Packet, error) {
	if len(data) != SetActiveSlotSize {
		return nil, fmt.Errorf("SetActiveSlot payload must be %d bytes", SetActiveSlotSize)
	}
	return &ActiveSlot{
		Section: int32(binary.LittleEndian.Uint32(data[:4])),
		Slot:    int32(binary.LittleEndian.Uint32(data[4:])),
	}, nil
}
