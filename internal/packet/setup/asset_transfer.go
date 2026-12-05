package setup

import (
	"encoding/binary"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const AssetPartSize = 2_621_440

func InitializeAsset(asset Asset, size int32) (packet.Raw, error) {
	header := wire.NewWriter(4)
	binary.LittleEndian.PutUint32(header.Data, uint32(size))
	if err := asset.appendTo(header); err != nil {
		return packet.Raw{}, err
	}
	return packet.Raw{PacketID: 24, Payload: header.Data}, nil
}

func AssetPart(data []byte) (packet.Raw, error) {
	part := wire.NewWriter(1)
	part.Data[0] = 1
	if err := part.Bytes(data, AssetPartSize, "Part"); err != nil {
		return packet.Raw{}, err
	}
	payload, err := wire.Compress(part.Data, 4_096_006)
	if err != nil {
		return packet.Raw{}, fmt.Errorf("compress asset part: %w", err)
	}
	return packet.Raw{PacketID: 25, Payload: payload}, nil
}

func FinalizeAsset() packet.Raw { return packet.Raw{PacketID: 26} }

func RebuildCommonAssets() packet.Raw { return packet.Raw{PacketID: 28} }
