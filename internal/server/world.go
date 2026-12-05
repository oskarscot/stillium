package server

import (
	"fmt"
	"uuid"

	"github.com/oskarscot/stillium/internal/config"
	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/assets"
	"github.com/oskarscot/stillium/internal/packet/world"
)

const unknownTexture = "BlockTextures/Unknown.png"

// worldTemplate holds the immutable terrain and registry packets used by each limbo world
type worldTemplate struct {
	registries  []packet.Packet
	terrain     []packet.Packet
	spawn       world.Position
	minSectionY int32
	maxSectionY int32
}

// playerWorld is owned by one player and discarded when they disconnect
type playerWorld struct {
	id       uuid.UUID
	template *worldTemplate
}

func (template *worldTemplate) newWorld() *playerWorld {
	return &playerWorld{id: uuid.New(), template: template}
}

func loadWorldTemplate(cfg config.WorldConfig, archive *commonAssetArchive) (*worldTemplate, error) {
	prefab, err := readWorldPrefab(cfg.Prefab)
	if err != nil {
		return nil, err
	}
	blocks, ids, err := loadPrefabBlocks(archive, prefab.Blocks)
	if err != nil {
		return nil, fmt.Errorf("prefab %q: %w", cfg.Prefab, err)
	}
	template, err := compileWorldPrefab(prefab, cfg.Spawn, ids)
	if err != nil {
		return nil, fmt.Errorf("compile prefab %q: %w", cfg.Prefab, err)
	}
	registries, err := assets.BlockRegistries(blocks, unknownTexture)
	if err != nil {
		return nil, err
	}

	defaults, err := assets.DefaultRegistries(unknownTexture)
	if err != nil {
		return nil, err
	}
	categories, err := loadCategoryPackets(archive)
	if err != nil {
		return nil, err
	}

	template.registries = append(registries, defaults...)
	template.registries = append(template.registries, categories...)
	return template, nil
}
