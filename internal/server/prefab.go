package server

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/oskarscot/stillium/internal/config"
	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/world"
)

const (
	prefabSuffix   = ".prefab.json"
	prefabVersion  = 8
	prefabAnchorXZ = world.ChunkWidth / 2
)

type worldPrefab struct {
	Version  int
	AnchorX  *int32
	AnchorY  *int32
	AnchorZ  *int32
	Blocks   []prefabBlock
	Fluids   []json.RawMessage
	Entities []json.RawMessage
}

type prefabBlock struct {
	X, Y, Z                   *int32
	Name                      string
	Rotation, Filler, Support int
	Components                map[string]json.RawMessage
}

type blockPosition struct{ x, y, z int32 }

func readWorldPrefab(prefabName string) (worldPrefab, error) {
	var prefab worldPrefab
	name := strings.TrimSuffix(prefabName, prefabSuffix)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		return prefab, fmt.Errorf("invalid prefab name %q", prefabName)
	}
	filename := filepath.Join("prefabs", name+prefabSuffix)
	data, err := os.ReadFile(filename)
	if err != nil {
		return prefab, fmt.Errorf("read prefab %s: %w", filename, err)
	}
	if err := json.Unmarshal(data, &prefab); err != nil {
		return prefab, fmt.Errorf("decode prefab %s: %w", filename, err)
	}
	return prefab, nil
}

func compileWorldPrefab(prefab worldPrefab, cfg config.SpawnPosition, blockIDs map[string]uint32) (*worldTemplate, error) {
	spawn := world.Position{X: cfg.X, Y: cfg.Y, Z: cfg.Z}
	for _, coordinate := range [...]float64{spawn.X, spawn.Y, spawn.Z} {
		if math.IsNaN(coordinate) || coordinate < math.MinInt32 || coordinate >= float64(math.MaxInt32)+1 {
			return nil, fmt.Errorf("world spawn must have finite world coordinates")
		}
	}
	if prefab.Version != prefabVersion {
		return nil, fmt.Errorf("unsupported Hytale prefab version %d (expected %d)", prefab.Version, prefabVersion)
	}
	if prefab.AnchorX == nil || prefab.AnchorY == nil || prefab.AnchorZ == nil {
		return nil, fmt.Errorf("prefab is missing anchor coordinates")
	}
	if len(prefab.Fluids) != 0 || len(prefab.Entities) != 0 {
		return nil, fmt.Errorf("world prefabs currently support static blocks only")
	}

	// paste the prefab by its anchor at the center of the first chunk, on Y=0
	placed := make(map[blockPosition]uint32, len(prefab.Blocks))
	for i, block := range prefab.Blocks {
		if block.X == nil || block.Y == nil || block.Z == nil {
			return nil, fmt.Errorf("prefab block %d is missing coordinates", i)
		}
		if block.Rotation != 0 || block.Filler != 0 || block.Support != 0 || len(block.Components) != 0 {
			return nil, fmt.Errorf("block %q at (%d, %d, %d) has unsupported prefab state", block.Name, *block.X, *block.Y, *block.Z)
		}
		id, ok := blockIDs[block.Name]
		if !ok {
			return nil, fmt.Errorf("block %q is missing from the world block registry", block.Name)
		}
		x := int64(*block.X) - int64(*prefab.AnchorX) + prefabAnchorXZ
		y := int64(*block.Y) - int64(*prefab.AnchorY)
		z := int64(*block.Z) - int64(*prefab.AnchorZ) + prefabAnchorXZ
		if x < math.MinInt32 || x > math.MaxInt32 || y < math.MinInt32 || y > math.MaxInt32 || z < math.MinInt32 || z > math.MaxInt32 {
			return nil, fmt.Errorf("placed block is outside the supported world coordinates")
		}
		pos := blockPosition{int32(x), int32(y), int32(z)}
		if _, exists := placed[pos]; exists {
			return nil, fmt.Errorf("multiple prefab blocks at (%d, %d, %d)", *block.X, *block.Y, *block.Z)
		}
		placed[pos] = id
	}

	terrain, minSectionY, maxSectionY, err := compileWorldTerrain(placed, spawn)
	if err != nil {
		return nil, err
	}
	return &worldTemplate{
		terrain:     terrain,
		spawn:       spawn,
		minSectionY: minSectionY,
		maxSectionY: maxSectionY,
	}, nil
}

type columnPosition struct{ x, z int32 }

type prefabColumn struct {
	heights  [world.ColumnArea]int32
	sections map[int32]*world.BlockSection
}

func compileWorldTerrain(blocks map[blockPosition]uint32, spawn world.Position) ([]packet.Packet, int32, int32, error) {
	columns := make(map[columnPosition]*prefabColumn)
	getColumn := func(pos columnPosition) *prefabColumn {
		column := columns[pos]
		if column == nil {
			column = &prefabColumn{sections: make(map[int32]*world.BlockSection)}
			for i := range column.heights {
				column.heights[i] = math.MinInt32 // the Hytale empty-height sentinel
			}
			columns[pos] = column
		}
		return column
	}

	// the client also expects the empty columns immediately around the spawn
	spawnX := int32(math.Floor(spawn.X)) >> world.ChunkBits
	spawnZ := int32(math.Floor(spawn.Z)) >> world.ChunkBits
	spawnY := int32(math.Floor(spawn.Y)) >> world.ChunkBits
	for x := spawnX - 1; x <= spawnX+1; x++ {
		for z := spawnZ - 1; z <= spawnZ+1; z++ {
			getColumn(columnPosition{x, z})
		}
	}
	minSectionY, maxSectionY := spawnY, spawnY
	sectionYs := map[int32]struct{}{spawnY: {}}
	const mask = world.ChunkWidth - 1
	for pos, id := range blocks {
		if id == 0 {
			continue
		}
		column := getColumn(columnPosition{pos.x >> world.ChunkBits, pos.z >> world.ChunkBits})
		index := (pos.z&mask)*world.ChunkWidth + (pos.x & mask)
		column.heights[index] = max(column.heights[index], pos.y)
		y := pos.y >> world.ChunkBits
		minSectionY = min(minSectionY, y)
		maxSectionY = max(maxSectionY, y)
		sectionYs[y] = struct{}{}
		section := column.sections[y]
		if section == nil {
			section = new(world.BlockSection)
			column.sections[y] = section
		}
		section.SetBlock(pos.x, pos.y, pos.z, id)
	}

	positions := make([]columnPosition, 0, len(columns))
	for pos := range columns {
		positions = append(positions, pos)
	}
	slices.SortFunc(positions, func(a, b columnPosition) int {
		if a.x != b.x {
			return cmp.Compare(a.x, b.x)
		}
		return cmp.Compare(a.z, b.z)
	})
	ys := make([]int32, 0, len(sectionYs))
	for y := range sectionYs {
		ys = append(ys, y)
	}
	slices.Sort(ys)

	tint := world.UniformTintmap(0xffffff)
	var terrain []packet.Packet
	for _, pos := range positions {
		column := columns[pos]
		header, err := world.SetColumn(pos.x, pos.z, column.heights, tint)
		if err != nil {
			return nil, 0, 0, err
		}
		terrain = append(terrain, header)
		for _, y := range ys {
			section := column.sections[y]
			if section == nil {
				absent, err := world.SetAbsentChunk(pos.x, y, pos.z)
				if err != nil {
					return nil, 0, 0, err
				}
				terrain = append(terrain, absent)
				continue
			}
			content, err := world.SetChunk(pos.x, y, pos.z, section.Encode())
			if err != nil {
				return nil, 0, 0, err
			}
			terrain = append(terrain, content)
		}
	}
	return terrain, minSectionY, maxSectionY, nil
}
