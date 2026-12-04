package setup

import (
	"encoding/binary"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
)

const (
	ViewRadiusID   = 32
	ViewRadiusSize = 4
)

type ViewRadius struct {
	Value int32
}

func (*ViewRadius) ID() uint32 { return ViewRadiusID }

func (p *ViewRadius) Serialize() ([]byte, error) {
	if p.Value < 0 {
		return nil, fmt.Errorf("ViewRadius must be non-negative")
	}
	return binary.LittleEndian.AppendUint32(nil, uint32(p.Value)), nil
}

func (*ViewRadius) Deserialize(payload []byte) (packet.Packet, error) {
	if len(payload) != ViewRadiusSize {
		return nil, fmt.Errorf("ViewRadius payload must be %d bytes", ViewRadiusSize)
	}
	value := int32(binary.LittleEndian.Uint32(payload))
	if value < 0 {
		return nil, fmt.Errorf("ViewRadius must be non-negative")
	}
	return &ViewRadius{Value: value}, nil
}
