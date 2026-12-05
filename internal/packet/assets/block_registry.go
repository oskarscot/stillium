package assets

import (
	"encoding/binary"
	"math"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	UpdateBlockTypesID    = 40
	UpdateBlockHitboxesID = 41
	FirstPrefabBlockID    = 4 // block IDs 0 through 3 are the built-in block slots
)

type BlockDefinition struct {
	Name          string
	Textures      []CubeTexture
	SideMask      string
	Opacity       byte
	AlphaBlending bool
	Tints         [6]uint32
	BiomeTints    [6]*int32
	Movement      BlockMovement
}

type CubeTexture struct {
	Faces  [6]string // top, bottom, front, back, left, right
	Weight float32
}

type BlockMovement struct {
	Drag                      *float32
	Friction                  *float32
	HorizontalSpeedMultiplier *float32
	JumpForceMultiplier       *float32
}

// encodes the built-in slots followed by the blocks used in the prefab
func BlockRegistries(prefabBlocks []BlockDefinition, unknownTexture string) ([]packet.Packet, error) {
	builtins := [FirstPrefabBlockID]BlockDefinition{{Name: "Empty"}, {Name: "Unknown"}, {Name: "Debug_Cube"}, {Name: "Debug_Model"}}
	entries := append(builtins[:], prefabBlocks...)
	blocks := wire.NewWriter(7)
	blocks.Data[0] = 1
	binary.LittleEndian.PutUint32(blocks.Data[2:6], uint32(len(entries)))
	blocks.Data[6] = 15 // rebuild textures, models, and map geometry on initialization
	blocks.Data = binary.AppendUvarint(blocks.Data, uint64(len(entries)))

	for id, entry := range entries {
		blocks.Data = binary.LittleEndian.AppendUint32(blocks.Data, uint32(id))
		if err := appendBlockDefinition(blocks, entry, unknownTexture, id); err != nil {
			return nil, err
		}
	}
	blockPacket, err := registryPacket(UpdateBlockTypesID, blocks.Data)
	if err != nil {
		return nil, err
	}

	hitboxes := wire.NewWriter(6)
	hitboxes.Data[0] = 1
	binary.LittleEndian.PutUint32(hitboxes.Data[2:6], 2)
	hitboxes.Data = append(hitboxes.Data, 2)
	hitboxes.Data = binary.LittleEndian.AppendUint32(hitboxes.Data, 0)
	hitboxes.Data = append(hitboxes.Data, 1) // hitbox 0 is the full cube
	for _, coordinate := range [...]float32{0, 0, 0, 1, 1, 1} {
		hitboxes.Data = binary.LittleEndian.AppendUint32(hitboxes.Data, math.Float32bits(coordinate))
	}
	hitboxes.Data = binary.LittleEndian.AppendUint32(hitboxes.Data, 1)
	hitboxes.Data = append(hitboxes.Data, 0) // hitbox 1 is empty for air
	hitboxPacket, err := registryPacket(UpdateBlockHitboxesID, hitboxes.Data)
	if err != nil {
		return nil, err
	}
	return []packet.Packet{blockPacket, hitboxPacket}, nil
}

func appendBlockDefinition(parent *wire.Writer, block BlockDefinition, fallbackTexture string, id int) error {
	const blockDefinitionSize = 277
	const offsetTableStart = 177
	w := wire.AppendWriter(parent.Data, blockDefinitionSize)
	header := w.Header()
	for slot := offsetTableStart; slot < len(header); slot += 4 {
		w.Field(slot, -1, false)
	}
	if id == 1 {
		header[4] = 1
	}
	header[7] = block.Opacity
	if block.AlphaBlending {
		header[30] = 1
	}
	if id == 0 {
		header[7] = 3 // transparent air
		binary.LittleEndian.PutUint32(header[8:12], 1)
		binary.LittleEndian.PutUint32(header[12:16], 1)
	} else {
		header[5] = 2  // cube
		header[6] = 1  // solid material
		header[31] = 2 // fullbright shading for the static world
	}

	// tint and biome tint are fixed fields that the client reads while building its atlas
	header[0] |= (1 << 3) | (1 << 4)
	for i := 61; i < 109; i++ {
		header[i] = 255
	}
	for i, color := range block.Tints {
		if color != 0 {
			binary.LittleEndian.PutUint32(header[61+i*4:], color)
		}
		if tint := block.BiomeTints[i]; tint != nil {
			binary.LittleEndian.PutUint32(header[85+i*4:], uint32(*tint))
		}
	}
	binary.LittleEndian.PutUint32(header[173:177], 0x80000000) // no transition tag

	// default scale, animation speed, and block movement settings
	for _, offset := range [...]int{16, 20, 114, 118, 122, 139, 143, 151} {
		binary.LittleEndian.PutUint32(header[offset:], math.Float32bits(1))
	}
	binary.LittleEndian.PutUint32(header[131:135], math.Float32bits(0.82)) // drag
	binary.LittleEndian.PutUint32(header[135:139], math.Float32bits(0.18)) // friction
	for _, setting := range [...]struct {
		offset int
		value  *float32
	}{
		{131, block.Movement.Drag},
		{135, block.Movement.Friction},
		{143, block.Movement.HorizontalSpeedMultiplier},
		{151, block.Movement.JumpForceMultiplier},
	} {
		if setting.value != nil {
			binary.LittleEndian.PutUint32(header[setting.offset:], math.Float32bits(*setting.value))
		}
	}
	if err := w.OptionalString(181, 7, 4096000, "Block name", &block.Name); err != nil {
		return err
	}

	w.Field(185, 8, true)         // shader effect
	w.Data = append(w.Data, 1, 0) // the None shader

	w.Field(193, 10, true) // model texture
	w.Data = append(w.Data, 1)
	model := wire.AppendWriter(w.Data, 5)
	model.Header()[0] = 1
	binary.LittleEndian.PutUint32(model.Header()[1:5], math.Float32bits(1))
	if err := model.String(fallbackTexture, 4096000, "Model texture"); err != nil {
		return err
	}
	w.Data = model.Data

	textures := block.Textures
	if len(textures) == 0 {
		textures = []CubeTexture{uniformCubeTexture(fallbackTexture)}
	}
	w.Field(209, 14, true) // cube textures
	w.Data = binary.AppendUvarint(w.Data, uint64(len(textures)))
	for _, texture := range textures {
		if err := appendCubeTexture(w, texture); err != nil {
			return err
		}
	}
	if block.SideMask != "" {
		if err := w.OptionalString(213, 15, 4096000, "Cube side mask", &block.SideMask); err != nil {
			return err
		}
	}
	// the client looks up the Use interaction even on blocks with none defined
	w.Field(257, 26, true)
	w.Data = append(w.Data, 0)
	parent.Data = w.Data
	return nil
}

func uniformCubeTexture(texture string) CubeTexture {
	return CubeTexture{Faces: [6]string{texture, texture, texture, texture, texture, texture}, Weight: 1}
}

func appendCubeTexture(w *wire.Writer, texture CubeTexture) error {
	cube := wire.AppendWriter(w.Data, 29)
	binary.LittleEndian.PutUint32(cube.Header()[1:5], math.Float32bits(texture.Weight))
	for face, name := range texture.Faces {
		if err := cube.OptionalString(5+face*4, face, 4096000, "Face texture", &name); err != nil {
			return err
		}
	}
	w.Data = cube.Data
	return nil
}
