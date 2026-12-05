package world

import (
	"encoding/binary"
	"math"

	"github.com/oskarscot/stillium/internal/packet"
)

// initializes the renderer with a fixed midday sky
func DaylightPackets() []packet.Packet {
	timeSettings := binary.LittleEndian.AppendUint32(nil, 1800)
	timeSettings = binary.LittleEndian.AppendUint32(timeSettings, 900)
	timeSettings = append(timeSettings, 8, 1) // eight moon phases, time paused

	gameTime := binary.LittleEndian.AppendUint64([]byte{1}, 43200)
	gameTime = binary.LittleEndian.AppendUint32(gameTime, 0)

	weather := binary.LittleEndian.AppendUint32(nil, 1) // the daylight weather index
	weather = binary.LittleEndian.AppendUint32(weather, 0)

	return []packet.Packet{
		packet.Raw{PacketID: 145, Payload: timeSettings},
		packet.Raw{PacketID: 146, Payload: gameTime},
		packet.Raw{PacketID: 149, Payload: weather},
		packet.Raw{PacketID: 360, Payload: floatPayload(100, 0)},
		packet.Raw{PacketID: 361, Payload: floatPayload(0.3, 8, 4, 0.25, 0.3)},
	}
}

func floatPayload(values ...float32) []byte {
	data := make([]byte, 0, 4*len(values))
	for _, value := range values {
		data = binary.LittleEndian.AppendUint32(data, math.Float32bits(value))
	}
	return data
}
