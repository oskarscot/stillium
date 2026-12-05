package world

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const maxSkinPartSize = 96

type PlayerSkin struct {
	BodyCharacteristic string
	Underwear          string
	Face               string
	Eyes               string
	Ears               string
	Mouth              string
	FacialHair         string
	Haircut            string
	Eyebrows           string
	Pants              string
	Overpants          string
	Undertop           string
	Overtop            string
	Shoes              string
	HeadAccessory      string
	FaceAccessory      string
	EarAccessory       string
	SkinFeature        string
	Gloves             string
	Cape               string
}

func ParsePlayerSkin(raw string) (*PlayerSkin, error) {
	if raw == "" {
		return nil, nil
	}
	var skin *PlayerSkin
	if err := json.Unmarshal([]byte(raw), &skin); err != nil {
		return nil, fmt.Errorf("invalid player skin JSON")
	}
	if skin == nil {
		return nil, nil
	}
	for _, part := range skin.parts() {
		if len(part) > maxSkinPartSize || strings.IndexFunc(part, func(r rune) bool { return r > 127 }) != -1 {
			return nil, fmt.Errorf("invalid player skin part")
		}
	}
	if skin.Face == "" || skin.Ears == "" || skin.Mouth == "" {
		return nil, fmt.Errorf("player skin is missing face, ears, or mouth")
	}
	return skin, nil
}

func (s *PlayerSkin) parts() [20]string {
	return [...]string{
		s.BodyCharacteristic, s.Underwear, s.Face, s.Eyes, s.Ears, s.Mouth,
		s.FacialHair, s.Haircut, s.Eyebrows, s.Pants, s.Overpants, s.Undertop,
		s.Overtop, s.Shoes, s.HeadAccessory, s.FaceAccessory, s.EarAccessory,
		s.SkinFeature, s.Gloves, s.Cape,
	}
}

func (s *PlayerSkin) appendUpdate(data []byte) ([]byte, error) {
	w := wire.AppendWriter(append(data, 4, 1), 83) // player skin component with a skin present
	for i, part := range s.parts() {
		w.Field(3+i*4, i, part != "")
		if part != "" {
			if err := w.String(part, maxSkinPartSize, "Skin part"); err != nil {
				return nil, err
			}
		}
	}
	return w.Data, nil
}
