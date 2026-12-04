package setup

import (
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
)

const (
	RequestAssetsID      = 23
	RequestAssetsMinSize = assetListMinSize
	RequestAssetsMaxSize = assetListMaxSize
)

type RequestAssets struct {
	Assets []Asset
}

func (*RequestAssets) ID() uint32 { return RequestAssetsID }

func (p *RequestAssets) Serialize() ([]byte, error) {
	payload, err := serializeAssetList(p.Assets)
	if err != nil {
		return nil, fmt.Errorf("encode RequestAssets: %w", err)
	}
	return payload, nil
}

func (*RequestAssets) Deserialize(payload []byte) (packet.Packet, error) {
	return DecodeRequestAssets(payload, RequestAssetsMaxSize)
}

// DecodeRequestAssets limits both the compressed and uncompressed payload sizes.
func DecodeRequestAssets(payload []byte, maxSize int) (packet.Packet, error) {
	if maxSize < RequestAssetsMinSize || maxSize > RequestAssetsMaxSize {
		return nil, fmt.Errorf("invalid RequestAssets size limit: %d", maxSize)
	}
	assets, err := deserializeAssetList(payload, maxSize)
	if err != nil {
		return nil, fmt.Errorf("decode RequestAssets: %w", err)
	}
	return &RequestAssets{Assets: assets}, nil
}
