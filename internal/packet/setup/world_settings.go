package setup

import (
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
)

const (
	WorldSettingsID      = 20
	WorldSettingsMinSize = assetListMinSize
	WorldSettingsMaxSize = assetListMaxSize
)

type WorldSettings struct {
	RequiredAssets []Asset
}

func (*WorldSettings) ID() uint32 { return WorldSettingsID }

func (p *WorldSettings) Serialize() ([]byte, error) {
	payload, err := serializeAssetList(p.RequiredAssets)
	if err != nil {
		return nil, fmt.Errorf("encode WorldSettings: %w", err)
	}
	return payload, nil
}

func (*WorldSettings) Deserialize(payload []byte) (packet.Packet, error) {
	assets, err := deserializeAssetList(payload, WorldSettingsMaxSize)
	if err != nil {
		return nil, fmt.Errorf("decode WorldSettings: %w", err)
	}
	return &WorldSettings{RequiredAssets: assets}, nil
}
