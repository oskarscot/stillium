package assets

import (
	"encoding/binary"
	"math"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/interaction"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

func hotbarRegistries() ([]packet.Packet, error) {
	const changeSlotID = 1
	// the indexed registry reserves space through the only interaction record
	change := wire.NewWriter(38)
	change.Header()[1] = 2 // wait for data from none
	binary.LittleEndian.PutUint32(change.Header()[6:10], math.Float32bits(1))
	binary.LittleEndian.PutUint32(change.Header()[10:14], 3)     // ignore item changes
	binary.LittleEndian.PutUint32(change.Header()[14:18], 1<<31) // use the target slot from the client request
	change.Field(18, 0, false)
	change.Field(22, 1, false)
	change.Field(26, -1, true)
	change.Data = append(change.Data, emptyInteractionRules()...)
	change.Field(30, 2, false)
	change.Field(34, 3, false)

	root := wire.NewWriter(34)
	name := "*Default_Swap"
	if err := root.OptionalString(6, 0, 4096000, "Root interaction ID", &name); err != nil {
		return nil, err
	}
	root.Field(10, -1, true)
	root.Data = binary.LittleEndian.AppendUint32(append(root.Data, 1), changeSlotID)
	root.Field(14, 1, true)
	cooldown := wire.AppendWriter(root.Data, 15)
	cooldown.Header()[6] = 1 // skip cooldown reset
	cooldownID := "ChangeActiveSlot"
	if err := cooldown.OptionalString(7, 0, 4096000, "Cooldown ID", &cooldownID); err != nil {
		return nil, err
	}
	cooldown.Field(11, 1, true)
	cooldown.Data = binary.LittleEndian.AppendUint32(append(cooldown.Data, 1), 0)
	root.Data = cooldown.Data
	root.Field(18, 2, false)
	root.Field(22, -1, true)
	root.Data = append(root.Data, emptyInteractionRules()...)
	root.Field(26, 3, false)
	root.Field(30, 4, false)

	packets := make([]packet.Packet, 0, 3)
	for _, entry := range [...]struct {
		packetID, index uint32
		record          []byte
	}{
		{66, changeSlotID, append([]byte{24}, change.Data...)}, // change active slot
		{67, interaction.HotbarSwapRoot, root.Data},
	} {
		raw := binary.LittleEndian.AppendUint32([]byte{1, byte(UpdateInit)}, entry.index+1)
		raw = binary.LittleEndian.AppendUint32(append(raw, 1), entry.index)
		pkt, err := registryPacket(entry.packetID, append(raw, entry.record...))
		if err != nil {
			return nil, err
		}
		packets = append(packets, pkt)
	}

	unarmed := binary.LittleEndian.AppendUint32([]byte{1, byte(UpdateInit), 1, interaction.SwapFromType}, interaction.HotbarSwapRoot)
	pkt, err := registryPacket(68, unarmed)
	if err != nil {
		return nil, err
	}
	return append(packets, pkt), nil
}

func emptyInteractionRules() []byte {
	rules := make([]byte, 33)
	for offset := 1; offset < len(rules); offset += 4 {
		binary.LittleEndian.PutUint32(rules[offset:offset+4], ^uint32(0))
	}
	return rules
}
