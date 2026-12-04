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

// EmptyInitPackets returns the registry initialization packets required by build 258.
func EmptyInitPackets() []packet.Packet {
	initType := byte(UpdateInit)

	// presence byte marks an explicit empty collection and the trailing varint is its count
	collection := []byte{1, initType, 0}
	required := []byte{initType, 0}
	indexed := []byte{1, initType, 0, 0, 0, 0, 0}             // MaxId is a little-endian int32
	indexedWithFlags := []byte{1, initType, 0, 0, 0, 0, 0, 0} // The flags byte follows MaxId

	// collection offset is zero and the absent removal list has offset -1
	collectionWithRemovals := []byte{1, initType, 0, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 0}
	collectionWithRemovalsAndFlags := []byte{1, initType, 0, 0, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 0}

	return []packet.Packet{
		emptyRegistryInit{id: 40, raw: indexedWithFlags},               // UpdateBlockTypes
		emptyRegistryInit{id: 41, raw: indexed},                        // UpdateBlockHitboxes
		emptyRegistryInit{id: 42, raw: indexed},                        // UpdateBlockSoundSets
		emptyRegistryInit{id: 43, raw: indexed},                        // UpdateItemSoundSets
		emptyRegistryInit{id: 44, raw: collection},                     // UpdateBlockParticleSets
		emptyRegistryInit{id: 45, raw: required},                       // UpdateBlockBreakingDecals
		emptyRegistryInit{id: 46, raw: collection},                     // UpdateBlockSets
		emptyRegistryInit{id: 47, raw: indexed},                        // UpdateWeathers
		emptyRegistryInit{id: 48, raw: collection},                     // UpdateTrails
		emptyRegistryInit{id: 49, raw: collectionWithRemovals},         // UpdateParticleSystems
		emptyRegistryInit{id: 50, raw: collectionWithRemovals},         // UpdateParticleSpawners
		emptyRegistryInit{id: 51, raw: indexed},                        // UpdateEntityEffects
		emptyRegistryInit{id: 52, raw: collection},                     // UpdateItemPlayerAnimations
		emptyRegistryInit{id: 53, raw: indexed},                        // UpdateModelvfxs
		emptyRegistryInit{id: 54, raw: collectionWithRemovalsAndFlags}, // UpdateItems
		emptyRegistryInit{id: 55, raw: indexed},                        // UpdateItemQualities
		emptyRegistryInit{id: 56, raw: collection},                     // UpdateItemCategories
		emptyRegistryInit{id: 57, raw: indexed},                        // UpdateItemReticles
		emptyRegistryInit{id: 58, raw: collection},                     // UpdateFieldcraftCategories
		emptyRegistryInit{id: 59, raw: collection},                     // UpdateResourceTypes
		emptyRegistryInit{id: 60, raw: collectionWithRemovals},         // UpdateRecipes
		emptyRegistryInit{id: 61, raw: indexedWithFlags},               // UpdateEnvironments
		emptyRegistryInit{id: 62, raw: indexed},                        // UpdateAmbienceFX
		emptyRegistryInit{id: 63, raw: indexed},                        // UpdateFluidFX
		&UpdateTranslations{Type: UpdateInit, Translations: map[string]string{}},
		emptyRegistryInit{id: 65, raw: indexed},    // UpdateSoundEvents
		emptyRegistryInit{id: 66, raw: indexed},    // UpdateInteractions
		emptyRegistryInit{id: 67, raw: indexed},    // UpdateRootInteractions
		emptyRegistryInit{id: 68, raw: collection}, // UpdateUnarmedInteractions
		emptyRegistryInit{id: 72, raw: indexed},    // UpdateEntityStatTypes
		emptyRegistryInit{id: 73, raw: indexed},    // UpdateEntityUIComponents
		emptyRegistryInit{id: 74, raw: indexed},    // UpdateHitboxCollisionConfig
		emptyRegistryInit{id: 75, raw: indexed},    // UpdateRepulsionConfig
		emptyRegistryInit{id: 79, raw: indexed},    // UpdateSoundSets
		emptyRegistryInit{id: 80, raw: indexed},    // UpdateAudioCategories
		emptyRegistryInit{id: 81, raw: indexed},    // UpdateReverbEffects
		emptyRegistryInit{id: 82, raw: indexed},    // UpdateEqualizerEffects
		emptyRegistryInit{id: 83, raw: indexed},    // UpdateFluids
		emptyRegistryInit{id: 84, raw: indexed},    // UpdateTagPatterns
		emptyRegistryInit{id: 87, raw: indexed},    // UpdatePhysicalMaterials
		emptyRegistryInit{id: 88, raw: indexed},    // UpdateMusicContainers
		emptyRegistryInit{id: 89, raw: indexed},    // UpdateAudioStates
		emptyRegistryInit{id: 90, raw: collection}, // UpdateConnectedBlockRuleSets
		emptyRegistryInit{id: 91, raw: indexed},    // UpdateMusicTransitions
		emptyRegistryInit{id: 92, raw: indexed},    // UpdateStingers
		emptyRegistryInit{id: 93, raw: indexed},    // UpdateBeamConfigs
		emptyRegistryInit{id: 94, raw: indexed},    // UpdateAbilityKeywords
	}
}
