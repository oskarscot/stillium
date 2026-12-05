package packet

import "bytes"

// holds a packet payload that is ready to be framed, including any compression
type Raw struct {
	PacketID uint32
	Payload  []byte
}

func (p Raw) ID() uint32                 { return p.PacketID }
func (p Raw) Serialize() ([]byte, error) { return p.Payload, nil }
func (p Raw) Deserialize(data []byte) (Packet, error) {
	return Raw{PacketID: p.PacketID, Payload: bytes.Clone(data)}, nil
}
