package setup

import (
	"fmt"

	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	assetListMinSize = 1
	assetListMaxSize = 1677721600
	maxAssets        = 4096000
)

func serializeAssetList(assets []Asset) ([]byte, error) {
	w := wire.NewWriter(assetListMinSize)
	if assets != nil {
		w.Data[0] = 1
		if err := w.VarInt(len(assets), maxAssets, "Assets"); err != nil {
			return nil, err
		}
		for i, asset := range assets {
			if err := asset.appendTo(w); err != nil {
				return nil, fmt.Errorf("Assets[%d]: %w", i, err)
			}
			if len(w.Data) > assetListMaxSize {
				return nil, fmt.Errorf("asset list payload exceeds %d bytes", assetListMaxSize)
			}
		}
	}

	return wire.Compress(w.Data, assetListMaxSize)
}

func deserializeAssetList(payload []byte, maxSize int) ([]Asset, error) {
	raw, err := wire.Decompress(payload, assetListMinSize, maxSize)
	if err != nil {
		return nil, err
	}
	r, err := wire.NewReader(raw, assetListMinSize)
	if err != nil {
		return nil, err
	}

	var assets []Asset
	if raw[0]&1 != 0 {
		count, err := r.VarInt(maxAssets, "Assets")
		if err != nil {
			return nil, err
		}
		if count > (len(raw)-r.Pos)/assetMinSize {
			return nil, fmt.Errorf("Assets: %d assets do not fit in payload", count)
		}
		assets = make([]Asset, count)
		for i := range assets {
			assets[i], err = readAsset(r)
			if err != nil {
				return nil, fmt.Errorf("Assets[%d]: %w", i, err)
			}
		}
	}
	if err := r.Finish(); err != nil {
		return nil, err
	}
	return assets, nil
}
