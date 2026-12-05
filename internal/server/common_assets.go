package server

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"strings"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/setup"
)

type commonAssetArchive struct {
	*zip.ReadCloser
	catalog packet.Raw
	files   []commonAsset
	byName  map[string]commonAsset
}

type commonAsset struct {
	asset setup.Asset
	file  *zip.File
}

func openCommonAssets(filename string) (*commonAssetArchive, error) {
	archive, err := zip.OpenReader(filename)
	if err != nil {
		if archive != nil {
			archive.Close()
		}
		return nil, fmt.Errorf("open %s in the working directory: %w", filename, err)
	}
	common := &commonAssetArchive{ReadCloser: archive, byName: make(map[string]commonAsset)}
	if err := common.index(); err != nil {
		archive.Close()
		return nil, fmt.Errorf("index %s: %w", filename, err)
	}
	return common, nil
}

func (a *commonAssetArchive) index() error {
	hashes, err := a.readHashes()
	if err != nil {
		return err
	}
	var catalog []setup.Asset
	for _, file := range a.File {
		name, ok := strings.CutPrefix(file.Name, "Common/")
		if !ok || !file.Mode().IsRegular() {
			continue
		}
		switch path.Base(name) {
		case ".DS_Store", "Thumbs.db":
			continue
		}
		if strings.HasSuffix(name, ".hash") {
			continue
		}
		if name == "." || !fs.ValidPath(name) || strings.Contains(name, "\\") {
			return fmt.Errorf("invalid common asset path %q", file.Name)
		}
		if file.UncompressedSize64 > math.MaxInt32 {
			return fmt.Errorf("common asset %q exceeds the protocol size limit", name)
		}
		if _, ok := a.byName[name]; ok {
			return fmt.Errorf("duplicate common asset %q", name)
		}
		hash := hashes[name]
		if hash == "" {
			hash, err = hashAsset(file)
			if err != nil {
				return fmt.Errorf("hash %q: %w", name, err)
			}
		}

		asset := setup.Asset{Name: name, Hash: hash}
		entry := commonAsset{asset: asset, file: file}
		a.files = append(a.files, entry)
		a.byName[name] = entry
		catalog = append(catalog, asset)
	}
	if len(catalog) == 0 {
		return fmt.Errorf("no files under Common/")
	}
	payload, err := (&setup.WorldSettings{RequiredAssets: catalog}).Serialize()
	if err != nil {
		return fmt.Errorf("encode common asset catalog: %w", err)
	}
	a.catalog = packet.Raw{PacketID: setup.WorldSettingsID, Payload: payload}
	return nil
}

func (a *commonAssetArchive) readHashes() (map[string]string, error) {
	index, err := a.Open("CommonAssetsIndex.hashes")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open common asset hash index: %w", err)
	}
	defer index.Close()

	hashes := make(map[string]string)
	lines := bufio.NewScanner(index)
	for line := 1; lines.Scan(); line++ {
		text := lines.Text()
		if text == "VERSION=0" || text == "" {
			continue
		}
		hash, name, ok := strings.Cut(text, " ")
		if !ok || len(hash) != sha256.Size*2 || !fs.ValidPath(name) {
			return nil, fmt.Errorf("invalid common asset hash index at line %d", line)
		}
		if _, err := hex.DecodeString(hash); err != nil {
			return nil, fmt.Errorf("invalid hash at line %d: %w", line, err)
		}
		hashes[name] = strings.ToLower(hash)
	}
	if err := lines.Err(); err != nil {
		return nil, fmt.Errorf("read common asset hash index: %w", err)
	}
	return hashes, nil
}

func hashAsset(file *zip.File) (string, error) {
	reader, err := file.Open()
	if err != nil {
		return "", err
	}
	defer reader.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, reader); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (a *commonAssetArchive) requestedFiles(requested []setup.Asset) ([]commonAsset, error) {
	if requested == nil {
		return a.files, nil
	}
	files := make([]commonAsset, 0, len(requested))
	for _, asset := range requested {
		file, ok := a.byName[asset.Name]
		if !ok || file.asset.Hash != asset.Hash {
			return nil, fmt.Errorf("client requested an unadvertised asset %q", asset.Name)
		}
		files = append(files, file)
	}
	return files, nil
}

func (a commonAsset) send(ctx context.Context, write func(packet.Packet) error, buffer []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := a.file.Open()
	if err != nil {
		return err
	}
	defer file.Close()

	size := int(a.file.UncompressedSize64)
	initialize, err := setup.InitializeAsset(a.asset, int32(size))
	if err != nil {
		return err
	}
	if err := write(initialize); err != nil {
		return err
	}

	hash := sha256.New()
	reader := io.TeeReader(file, hash)
	for remaining := size; remaining > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		data := buffer[:min(remaining, len(buffer))]
		if _, err := io.ReadFull(reader, data); err != nil {
			return err
		}
		part, err := setup.AssetPart(data)
		if err != nil {
			return err
		}
		if err := write(part); err != nil {
			return err
		}
		remaining -= len(data)
	}
	// reading through EOF makes archive/zip verify the ZIP entry's checksum
	if _, err := io.ReadFull(reader, buffer[:1]); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("asset data exceeds its declared size")
		}
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != a.asset.Hash {
		return fmt.Errorf("asset data does not match its advertised SHA-256 hash")
	}
	return write(setup.FinalizeAsset())
}
