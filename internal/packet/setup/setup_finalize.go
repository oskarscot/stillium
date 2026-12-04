package setup

import (
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
)

const (
	SetupFinalizeID   = 33
	SetupFinalizeSize = 0
)

type SetupFinalize struct{}

func (*SetupFinalize) ID() uint32                 { return SetupFinalizeID }
func (*SetupFinalize) Serialize() ([]byte, error) { return []byte{}, nil }

func (*SetupFinalize) Deserialize(payload []byte) (packet.Packet, error) {
	if len(payload) != SetupFinalizeSize {
		return nil, fmt.Errorf("SetupFinalize payload must be empty")
	}
	return &SetupFinalize{}, nil
}
