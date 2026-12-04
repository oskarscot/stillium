package setup

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	assetHashSize    = 64
	assetMinSize     = assetHashSize + 1 // The name length VarInt is required.
	maxAssetNameSize = 512
)

type Asset struct {
	Hash string
	Name string
}

func (a Asset) appendTo(w *wire.Writer) error {
	if len(a.Hash) > assetHashSize || strings.IndexByte(a.Hash, 0) >= 0 || !isASCII(a.Hash) {
		return fmt.Errorf("asset hash must contain up to %d ASCII bytes without NUL", assetHashSize)
	}
	start := len(w.Data)
	w.Data = append(w.Data, make([]byte, assetHashSize)...)
	copy(w.Data[start:], a.Hash)
	return w.String(a.Name, maxAssetNameSize, "Asset.Name")
}

func readAsset(r *wire.Reader) (Asset, error) {
	hashBytes, err := r.Take(assetHashSize, "Asset.Hash")
	if err != nil {
		return Asset{}, err
	}
	hash, _, _ := bytes.Cut(hashBytes, []byte{0})
	if !isASCII(string(hash)) {
		return Asset{}, fmt.Errorf("asset hash is not ASCII")
	}
	name, err := r.String(maxAssetNameSize, "Asset.Name")
	if err != nil {
		return Asset{}, err
	}
	return Asset{Hash: string(hash), Name: name}, nil
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 128 {
			return false
		}
	}
	return true
}
