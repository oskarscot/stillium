package setup

import (
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
)

const (
	WorldLoadFinishedID   = 22
	WorldLoadFinishedSize = 0
)

type WorldLoadFinished struct{}

func (*WorldLoadFinished) ID() uint32                 { return WorldLoadFinishedID }
func (*WorldLoadFinished) Serialize() ([]byte, error) { return []byte{}, nil }

func (*WorldLoadFinished) Deserialize(payload []byte) (packet.Packet, error) {
	if len(payload) != WorldLoadFinishedSize {
		return nil, fmt.Errorf("WorldLoadFinished payload must be empty")
	}
	return &WorldLoadFinished{}, nil
}
