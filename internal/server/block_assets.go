package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/oskarscot/stillium/internal/packet/assets"
)

type nativeBlock struct {
	DrawType, Material, Opacity                                  string
	HitboxType, InteractionHitboxType                            string
	RequiresAlphaBlending                                        bool
	TextureSideMask                                              string
	Textures                                                     []nativeBlockTexture
	Tint, TintUp, TintDown                                       []string
	TintSouth, TintNorth                                         []string
	TintWest, TintEast                                           []string
	BiomeTint, BiomeTintUp, BiomeTintDown                        *int32
	BiomeTintSouth, BiomeTintNorth, BiomeTintWest, BiomeTintEast *int32
	MovementSettings                                             assets.BlockMovement
}

type nativeBlockTexture struct {
	All, Sides, UpDown     string
	Up, Down, South, North string
	West, East             string
	Weight                 *int
}

const (
	itemAssetsDir  = "Server/Item/Items/"
	blockAssetsDir = "Server/Item/Block/Blocks/"
)

// loadPrefabBlocks resolves only the block definitions referenced by the selected prefab
func loadPrefabBlocks(archive *commonAssetArchive, blocks []prefabBlock) ([]assets.BlockDefinition, map[string]uint32, error) {
	names := make(map[string]struct{})
	for _, block := range blocks {
		if block.Name != "Empty" {
			names[block.Name] = struct{}{}
		}
	}
	paths := make(map[string][]string)
	for _, file := range archive.File {
		if !strings.HasSuffix(file.Name, ".json") || !file.Mode().IsRegular() {
			continue
		}
		if strings.HasPrefix(file.Name, itemAssetsDir) || strings.HasPrefix(file.Name, blockAssetsDir) {
			name := strings.TrimSuffix(path.Base(file.Name), ".json")
			paths[name] = append(paths[name], file.Name)
		}
	}

	ids := map[string]uint32{"Empty": 0}
	definitions := make([]assets.BlockDefinition, 0, len(names))
	for _, name := range slices.Sorted(maps.Keys(names)) {
		block, err := readBlockAsset(&archive.Reader, paths, name, make(map[string]bool))
		if err != nil {
			return nil, nil, fmt.Errorf("load prefab block %q: %w", name, err)
		}
		definition, err := block.definition(name, archive.byName)
		if err != nil {
			return nil, nil, fmt.Errorf("load prefab block %q: %w", name, err)
		}
		ids[name] = assets.FirstPrefabBlockID + uint32(len(definitions))
		definitions = append(definitions, definition)
	}
	return definitions, ids, nil
}

func readBlockAsset(archive fs.FS, paths map[string][]string, name string, visiting map[string]bool) (*nativeBlock, error) {
	files := paths[name]
	if len(files) == 0 {
		return nil, fmt.Errorf("asset %q was not found in Assets.zip", name)
	}
	if len(files) > 1 {
		return nil, fmt.Errorf("asset %q is ambiguous in Assets.zip: %v", name, files)
	}
	filename := files[0]
	if visiting[name] {
		return nil, fmt.Errorf("cyclic parent reference at %q", name)
	}
	visiting[name] = true
	defer delete(visiting, name)

	data, err := fs.ReadFile(archive, filename)
	if err != nil {
		return nil, err
	}
	var item struct {
		Parent    string
		BlockType json.RawMessage
	}
	if err := json.Unmarshal(data, &item); err != nil {
		return nil, fmt.Errorf("decode %s: %w", filename, err)
	}
	if strings.HasPrefix(filename, blockAssetsDir) {
		item.BlockType = data
	}

	var block *nativeBlock
	if item.Parent != "" {
		block, err = readBlockAsset(archive, paths, item.Parent, visiting)
		if err != nil {
			return nil, err
		}
	}
	if len(item.BlockType) != 0 && !bytes.Equal(item.BlockType, []byte("null")) {
		if block == nil {
			block = &nativeBlock{}
		}
		if err := json.Unmarshal(item.BlockType, block); err != nil {
			return nil, fmt.Errorf("decode block in %s: %w", filename, err)
		}
	}
	return block, nil
}

func (b *nativeBlock) definition(name string, common map[string]commonAsset) (assets.BlockDefinition, error) {
	if b == nil {
		return assets.BlockDefinition{}, fmt.Errorf("asset has no block type")
	}
	if b.Material != "Solid" || (b.DrawType != "" && b.DrawType != "Cube") ||
		(b.HitboxType != "" && b.HitboxType != "Full") ||
		(b.InteractionHitboxType != "" && b.InteractionHitboxType != "Full") {
		return assets.BlockDefinition{}, fmt.Errorf("expected a solid cube with a full hitbox")
	}
	opacity := slices.Index([]string{"Solid", "Semitransparent", "Cutout", "Transparent"}, firstValue(b.Opacity, "Solid"))
	if opacity < 0 {
		return assets.BlockDefinition{}, fmt.Errorf("unknown block opacity %q", b.Opacity)
	}

	definition := assets.BlockDefinition{
		Name: name, SideMask: b.TextureSideMask, Opacity: byte(opacity),
		AlphaBlending: b.RequiresAlphaBlending, Movement: b.MovementSettings,
	}
	if definition.SideMask != "" {
		if _, ok := common[definition.SideMask]; !ok {
			return assets.BlockDefinition{}, fmt.Errorf("missing side mask %q", definition.SideMask)
		}
	}

	var totalWeight float32
	for _, texture := range b.Textures {
		variant := texture.cubeTexture()
		for _, filename := range variant.Faces {
			if _, ok := common[filename]; !ok {
				return assets.BlockDefinition{}, fmt.Errorf("missing block texture %q", filename)
			}
		}
		totalWeight += variant.Weight
		definition.Textures = append(definition.Textures, variant)
	}
	if len(definition.Textures) == 0 || totalWeight <= 0 {
		return assets.BlockDefinition{}, fmt.Errorf("cube has no usable texture variants")
	}
	for i := range definition.Textures {
		definition.Textures[i].Weight /= totalWeight
	}

	for i, colors := range [...][]string{b.TintUp, b.TintDown, b.TintSouth, b.TintNorth, b.TintWest, b.TintEast} {
		if len(colors) == 0 {
			colors = b.Tint
		}
		if len(colors) != 0 {
			color, err := blockTint(colors[0])
			if err != nil {
				return assets.BlockDefinition{}, err
			}
			definition.Tints[i] = color
		}
	}
	for i, tint := range [...]*int32{b.BiomeTintUp, b.BiomeTintDown, b.BiomeTintSouth, b.BiomeTintNorth, b.BiomeTintWest, b.BiomeTintEast} {
		if tint == nil {
			tint = b.BiomeTint
		}
		definition.BiomeTints[i] = tint
	}
	return definition, nil
}

func blockTint(color string) (uint32, error) {
	rgb := strings.TrimPrefix(color, "#")
	if len(rgb) == 3 {
		rgb = string([]byte{rgb[0], rgb[0], rgb[1], rgb[1], rgb[2], rgb[2]})
	}
	if len(rgb) != 6 {
		return 0, fmt.Errorf("invalid block tint %q", color)
	}
	value, err := strconv.ParseUint(rgb, 16, 24)
	if err != nil {
		return 0, fmt.Errorf("invalid block tint %q: %w", color, err)
	}
	return 0xff000000 | uint32(value), nil
}

func (t nativeBlockTexture) cubeTexture() assets.CubeTexture {
	sides := firstValue(t.Sides, t.All, unknownTexture)
	vertical := firstValue(t.UpDown, t.All, unknownTexture)
	weight := float32(1)
	if t.Weight != nil {
		weight = float32(max(0, *t.Weight))
	}
	return assets.CubeTexture{
		Faces: [6]string{
			firstValue(t.Up, vertical), firstValue(t.Down, vertical),
			firstValue(t.South, sides), firstValue(t.North, sides),
			firstValue(t.West, sides), firstValue(t.East, sides),
		},
		Weight: weight,
	}
}

func firstValue(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
