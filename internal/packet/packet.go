package packet

import "fmt"

type Packet interface {
	ID() uint32
	Deserialize([]byte) (Packet, error)
	Serialize() ([]byte, error)
}

type PacketDefinition struct {
	MinSize int
	MaxSize int
	Decoder func([]byte) (Packet, error)
}

type Registry struct {
	Packets map[uint32]PacketDefinition
}

func NewRegistry() *Registry {
	registry := &Registry{Packets: make(map[uint32]PacketDefinition)}

	return registry
}

func (r *Registry) RegisterPacket(id uint32, min int, max int, decoder func([]byte) (Packet, error)) {
	r.Packets[id] = PacketDefinition{
		MinSize: min,
		MaxSize: max,
		Decoder: decoder,
	}
}

func (r *Registry) GetPacket(id uint32) (PacketDefinition, error) {
	val, ok := r.Packets[id]
	if !ok {
		return PacketDefinition{}, fmt.Errorf("packet not found: %v", id)
	}

	return val, nil
}
