package world

import (
	"encoding/binary"
	"fmt"
	"math"
	"uuid"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	SetClientIDPacketID  = 100
	SetGameModeID        = 101
	JoinWorldID          = 104
	ClientReadyID        = 105
	ClientReadySize      = 1
	ClientMovementID     = 108
	ClientMovementSize   = 117
	ClientTeleportID     = 109
	SetNoClipID          = 121
	RequestNoClipID      = 122
	RequestNoClipSize    = 1
	EntityUpdatesID      = 161
	entityUpdatesMaxSize = 1677721600
	SetServerCameraID    = 280
	PlayerModelPath      = "Characters/Player.blockymodel"
	PlayerTexturePath    = "Characters/Player_Textures/Player_Greyscale.png"
)

type Position struct {
	X, Y, Z float64
}

func JoinWorld(id uuid.UUID, minSectionY, maxSectionY int32) packet.Raw {
	var data [26]byte
	data[0] = 3 // both vertical bounds are present
	copy(data[2:18], id[:])
	binary.LittleEndian.PutUint32(data[18:22], uint32(minSectionY))
	binary.LittleEndian.PutUint32(data[22:26], uint32(maxSectionY))
	return packet.Raw{PacketID: JoinWorldID, Payload: data[:]}
}

func SetClientID(id uint32) packet.Raw {
	return packet.Raw{PacketID: SetClientIDPacketID, Payload: binary.LittleEndian.AppendUint32(nil, id)}
}

func AdventureMode() packet.Raw {
	return packet.Raw{PacketID: SetGameModeID, Payload: []byte{0}}
}

func EnableCameraSwitching() packet.Raw {
	return packet.Raw{PacketID: SetServerCameraID, Payload: make([]byte, 182)}
}

type ClientReady struct {
	ReadyForChunks   bool
	ReadyForGameplay bool
}

func (*ClientReady) ID() uint32 { return ClientReadyID }

func (p *ClientReady) Serialize() ([]byte, error) {
	var flags byte
	if p.ReadyForChunks {
		flags |= 1
	}
	if p.ReadyForGameplay {
		flags |= 2
	}
	return []byte{flags}, nil
}

func (*ClientReady) Deserialize(payload []byte) (packet.Packet, error) {
	if len(payload) != ClientReadySize {
		return nil, fmt.Errorf("ClientReady payload must be %d byte", ClientReadySize)
	}
	return &ClientReady{
		ReadyForChunks:   payload[0]&1 != 0,
		ReadyForGameplay: payload[0]&2 != 0,
	}, nil
}

func ClientTeleport(id byte, pos Position, pitch float32) packet.Raw {
	var data [55]byte
	data[0] = id
	transform := modelTransform(pos, pitch)
	copy(data[5:54], transform[:])
	data[54] = 1 // reset velocity
	return packet.Raw{PacketID: ClientTeleportID, Payload: data[:]}
}

// supplies the local player model, appearance, and initial position
func (model PlayerModel) InitialState(id uint32, pos Position, pitch float32, skin *PlayerSkin) (packet.Raw, error) {
	updates := wire.NewWriter(9)
	updates.Field(1, 0, false) // removed entities
	updates.Field(5, 1, true)
	updates.Data = append(updates.Data, 1) // one entity update

	entity := wire.NewWriter(13)
	entity.Field(5, 0, false) // removed components
	entity.Field(9, 1, true)
	binary.LittleEndian.PutUint32(entity.Data[1:5], id)
	componentCount := byte(4) // model, equipment, stats, and transform
	if skin != nil {
		componentCount++
	}
	entity.Data = append(entity.Data, componentCount)
	entity.Data = append(entity.Data, model.component...)
	if skin != nil {
		var err error
		entity.Data, err = skin.appendUpdate(entity.Data)
		if err != nil {
			return packet.Raw{}, err
		}
	}
	equipment := wire.AppendWriter(append(entity.Data, 7), 13)
	equipment.Field(1, 0, true)
	equipment.Field(5, 1, false)
	equipment.Field(9, 2, false)
	equipment.Data = append(equipment.Data, 4, 0, 0, 0, 0) // four empty armor slots
	entity.Data = equipment.Data
	entity.Data = append(entity.Data, initialPlayerStats()...)
	entity.Data = append(entity.Data, 9) // the transform update
	transform := modelTransform(pos, pitch)
	entity.Data = append(entity.Data, transform[:]...)
	updates.Data = append(updates.Data, entity.Data...)

	payload, err := wire.Compress(updates.Data, entityUpdatesMaxSize)
	if err != nil {
		return packet.Raw{}, err
	}
	return packet.Raw{PacketID: EntityUpdatesID, Payload: payload}, nil
}

func modelTransform(pos Position, pitch float32) [49]byte {
	var data [49]byte
	data[0] = 7 // position, body orientation, and look orientation are present
	putPosition(data[1:25], pos)
	binary.LittleEndian.PutUint32(data[41:45], math.Float32bits(pitch))
	return data
}

// gives the world handler access to the absolute position and teleport acknowledgment
type ClientMovement struct {
	AbsolutePosition *Position
	TeleportAckID    *byte
	OnGround         bool
	payload          [ClientMovementSize]byte
}

func (*ClientMovement) ID() uint32 { return ClientMovementID }

func (p *ClientMovement) Serialize() ([]byte, error) {
	data := p.payload
	data[0] &^= 0x24
	if p.OnGround {
		data[0] |= 1
		data[3] |= 0x80
	} else {
		data[3] &^= 0x80
	}
	if p.AbsolutePosition != nil {
		data[0] |= 4
		putPosition(data[12:36], *p.AbsolutePosition)
	}
	if p.TeleportAckID != nil {
		data[0] |= 0x20
		data[60] = *p.TeleportAckID
	}
	return data[:], nil
}

func (*ClientMovement) Deserialize(payload []byte) (packet.Packet, error) {
	if len(payload) != ClientMovementSize {
		return nil, fmt.Errorf("ClientMovement payload must be %d bytes", ClientMovementSize)
	}
	p := &ClientMovement{OnGround: payload[0]&1 != 0 && payload[3]&0x80 != 0}
	copy(p.payload[:], payload)
	if payload[0]&4 != 0 {
		p.AbsolutePosition = &Position{
			X: math.Float64frombits(binary.LittleEndian.Uint64(payload[12:20])),
			Y: math.Float64frombits(binary.LittleEndian.Uint64(payload[20:28])),
			Z: math.Float64frombits(binary.LittleEndian.Uint64(payload[28:36])),
		}
	}
	if payload[0]&0x20 != 0 {
		ackID := payload[60]
		p.TeleportAckID = &ackID
	}
	return p, nil
}

func putPosition(dst []byte, pos Position) {
	binary.LittleEndian.PutUint64(dst[0:8], math.Float64bits(pos.X))
	binary.LittleEndian.PutUint64(dst[8:16], math.Float64bits(pos.Y))
	binary.LittleEndian.PutUint64(dst[16:24], math.Float64bits(pos.Z))
}
