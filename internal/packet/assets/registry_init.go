package assets

import (
	"bytes"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const maxEmptyRegistryPayload = 64

type emptyRegistryInit struct {
	id  uint32
	raw []byte
}

func (p emptyRegistryInit) ID() uint32 { return p.id }

func (p emptyRegistryInit) Serialize() ([]byte, error) {
	return wire.Compress(p.raw, maxEmptyRegistryPayload)
}

func (p emptyRegistryInit) Deserialize(payload []byte) (packet.Packet, error) {
	raw, err := wire.Decompress(payload, len(p.raw), maxEmptyRegistryPayload)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(raw, p.raw) {
		return nil, fmt.Errorf("packet %d does not match its empty Init payload", p.id)
	}
	return p, nil
}

// returns the registry initialization packets required by build 258
func EmptyInitPackets() []packet.Packet {
	initType := byte(UpdateInit)

	// presence byte marks an explicit empty collection and the trailing varint is its count
	collection := []byte{1, initType, 0}
	required := []byte{initType, 0}
	indexed := []byte{1, initType, 0, 0, 0, 0, 0}             // the MaxId field is a little-endian int32
	indexedWithFlags := []byte{1, initType, 0, 0, 0, 0, 0, 0} // the flags byte follows MaxId

	// collection offset is zero and the absent removal list has offset -1
	collectionWithRemovals := []byte{1, initType, 0, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 0}
	collectionWithRemovalsAndFlags := []byte{1, initType, 0, 0, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 0}

	return []packet.Packet{
		emptyRegistryInit{id: 40, raw: indexedWithFlags},               // packet UpdateBlockTypes
		emptyRegistryInit{id: 41, raw: indexed},                        // packet UpdateBlockHitboxes
		emptyRegistryInit{id: 42, raw: indexed},                        // packet UpdateBlockSoundSets
		emptyRegistryInit{id: 43, raw: indexed},                        // packet UpdateItemSoundSets
		emptyRegistryInit{id: 44, raw: collection},                     // packet UpdateBlockParticleSets
		emptyRegistryInit{id: 45, raw: required},                       // packet UpdateBlockBreakingDecals
		emptyRegistryInit{id: 46, raw: collection},                     // packet UpdateBlockSets
		emptyRegistryInit{id: 47, raw: indexed},                        // packet UpdateWeathers
		emptyRegistryInit{id: 48, raw: collection},                     // packet UpdateTrails
		emptyRegistryInit{id: 49, raw: collectionWithRemovals},         // packet UpdateParticleSystems
		emptyRegistryInit{id: 50, raw: collectionWithRemovals},         // packet UpdateParticleSpawners
		emptyRegistryInit{id: 51, raw: indexed},                        // packet UpdateEntityEffects
		emptyRegistryInit{id: 52, raw: collection},                     // packet UpdateItemPlayerAnimations
		emptyRegistryInit{id: 53, raw: indexed},                        // packet UpdateModelvfxs
		emptyRegistryInit{id: 54, raw: collectionWithRemovalsAndFlags}, // packet UpdateItems
		emptyRegistryInit{id: 55, raw: indexed},                        // packet UpdateItemQualities
		emptyRegistryInit{id: 56, raw: collection},                     // packet UpdateItemCategories
		emptyRegistryInit{id: 57, raw: indexed},                        // packet UpdateItemReticles
		emptyRegistryInit{id: 58, raw: collection},                     // packet UpdateFieldcraftCategories
		emptyRegistryInit{id: 59, raw: collection},                     // packet UpdateResourceTypes
		emptyRegistryInit{id: 60, raw: collectionWithRemovals},         // packet UpdateRecipes
		emptyRegistryInit{id: 61, raw: indexedWithFlags},               // packet UpdateEnvironments
		emptyRegistryInit{id: 62, raw: indexed},                        // packet UpdateAmbienceFX
		emptyRegistryInit{id: 63, raw: indexed},                        // packet UpdateFluidFX
		&UpdateTranslations{Type: UpdateInit, Translations: map[string]string{}},
		emptyRegistryInit{id: 65, raw: indexed},    // packet UpdateSoundEvents
		emptyRegistryInit{id: 66, raw: indexed},    // packet UpdateInteractions
		emptyRegistryInit{id: 67, raw: indexed},    // packet UpdateRootInteractions
		emptyRegistryInit{id: 68, raw: collection}, // packet UpdateUnarmedInteractions
		emptyRegistryInit{id: 72, raw: indexed},    // packet UpdateEntityStatTypes
		emptyRegistryInit{id: 73, raw: indexed},    // packet UpdateEntityUIComponents
		emptyRegistryInit{id: 74, raw: indexed},    // packet UpdateHitboxCollisionConfig
		emptyRegistryInit{id: 75, raw: indexed},    // packet UpdateRepulsionConfig
		emptyRegistryInit{id: 79, raw: indexed},    // packet UpdateSoundSets
		emptyRegistryInit{id: 80, raw: indexed},    // packet UpdateAudioCategories
		emptyRegistryInit{id: 81, raw: indexed},    // packet UpdateReverbEffects
		emptyRegistryInit{id: 82, raw: indexed},    // packet UpdateEqualizerEffects
		emptyRegistryInit{id: 83, raw: indexed},    // packet UpdateFluids
		emptyRegistryInit{id: 84, raw: indexed},    // packet UpdateTagPatterns
		emptyRegistryInit{id: 87, raw: indexed},    // packet UpdatePhysicalMaterials
		emptyRegistryInit{id: 88, raw: indexed},    // packet UpdateMusicContainers
		emptyRegistryInit{id: 89, raw: indexed},    // packet UpdateAudioStates
		emptyRegistryInit{id: 90, raw: collection}, // packet UpdateConnectedBlockRuleSets
		emptyRegistryInit{id: 91, raw: indexed},    // packet UpdateMusicTransitions
		emptyRegistryInit{id: 92, raw: indexed},    // packet UpdateStingers
		emptyRegistryInit{id: 93, raw: indexed},    // packet UpdateBeamConfigs
		emptyRegistryInit{id: 94, raw: indexed},    // packet UpdateAbilityKeywords
	}
}

func registryPacket(id uint32, raw []byte) (packet.Raw, error) {
	payload, err := wire.Compress(raw, 1677721600)
	if err != nil {
		return packet.Raw{}, fmt.Errorf("compress asset registry %d: %w", id, err)
	}
	return packet.Raw{PacketID: id, Payload: payload}, nil
}
