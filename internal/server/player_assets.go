package server

import (
	"encoding/json"
	"fmt"
	"io/fs"

	"github.com/oskarscot/stillium/internal/packet/world"
)

const playerModelAsset = "Server/Models/Human/Player.json"

func loadPlayerModel(archive *commonAssetArchive) (world.PlayerModel, error) {
	raw, err := fs.ReadFile(&archive.Reader, playerModelAsset)
	if err != nil {
		return world.PlayerModel{}, fmt.Errorf("read player model from Assets.zip: %w", err)
	}
	var definition struct {
		AnimationSets map[string]struct {
			Animations         []json.RawMessage
			NextAnimationDelay *world.AnimationDelay
		}
	}
	if err := json.Unmarshal(raw, &definition); err != nil {
		return world.PlayerModel{}, fmt.Errorf("decode %s: %w", playerModelAsset, err)
	}
	if len(definition.AnimationSets) == 0 {
		return world.PlayerModel{}, fmt.Errorf("%s has no animation sets", playerModelAsset)
	}

	sets := make(map[string]world.AnimationSet, len(definition.AnimationSets))
	for name, native := range definition.AnimationSets {
		if len(native.Animations) == 0 {
			return world.PlayerModel{}, fmt.Errorf("player animation set %q has no clips", name)
		}
		set := world.AnimationSet{
			Animations:         make([]world.AnimationClip, 0, len(native.Animations)),
			NextAnimationDelay: world.AnimationDelay{Min: 2, Max: 10},
		}
		if native.NextAnimationDelay != nil {
			set.NextAnimationDelay = *native.NextAnimationDelay
		}
		for _, rawClip := range native.Animations {
			clip := world.AnimationClip{
				Speed:            1,
				BlendingDuration: 0.2,
				Looping:          true,
				Weight:           1,
				PassiveLoopCount: 1,
			}
			if err := json.Unmarshal(rawClip, &clip); err != nil {
				return world.PlayerModel{}, fmt.Errorf("decode player animation set %q: %w", name, err)
			}
			if _, exists := archive.byName[clip.Path]; !exists {
				return world.PlayerModel{}, fmt.Errorf("player animation set %q references missing clip %q", name, clip.Path)
			}
			set.Animations = append(set.Animations, clip)
		}
		sets[name] = set
	}

	return world.NewPlayerModel(sets)
}
