package world

import (
	"encoding/binary"
	"math"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const UpdateVisibleHUDComponentsID = 230

func ShowBasicHUD() packet.Raw {
	// hotbar, reticle, chat, notifications, the utility slot selector, stamina, and health
	return packet.Raw{PacketID: UpdateVisibleHUDComponentsID, Payload: []byte{1, 7, 0, 2, 3, 5, 15, 18, 20}}
}

type PlayerModel struct {
	component []byte
}

func NewPlayerModel(sets map[string]AnimationSet) (PlayerModel, error) {
	data := []byte{3, 1} // a ModelUpdate with the model present
	data = binary.LittleEndian.AppendUint32(data, math.Float32bits(1))

	model := wire.AppendWriter(data, 99)
	for slot := 51; slot < 99; slot += 4 {
		model.Field(slot, -1, false)
	}
	model.Header()[0] = 1 // a physical hitbox is present
	copy(model.Header()[2:], floatPayload(1, 1.6, -0.4, -0.6, -1))
	copy(model.Header()[22:], floatPayload(-0.325, 0, -0.325, 0.325, 1.85, 0.325))

	id, path, texture := "Player", PlayerModelPath, PlayerTexturePath
	if err := model.OptionalString(51, 2, 4096000, "Model asset ID", &id); err != nil {
		return PlayerModel{}, err
	}
	if err := model.OptionalString(55, 3, 4096000, "Model path", &path); err != nil {
		return PlayerModel{}, err
	}
	if err := model.OptionalString(59, 4, 4096000, "Model texture", &texture); err != nil {
		return PlayerModel{}, err
	}

	model.Field(71, 7, true) // third-person camera offset used by the player model
	camera := wire.AppendWriter(model.Data, 21)
	camera.Header()[0] = 1
	copy(camera.Header()[1:], floatPayload(-0.35, 0.4, 2.75))
	camera.Field(13, -1, false)
	camera.Field(17, -1, false)
	model.Data = camera.Data
	model.Field(75, 8, true)
	if err := appendAnimationSets(model, sets); err != nil {
		return PlayerModel{}, err
	}
	return PlayerModel{component: model.Data}, nil
}
