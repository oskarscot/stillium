package assets

import (
	"fmt"
	"maps"
	"slices"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	UpdateTranslationsID      = 64
	UpdateTranslationsMinSize = 2
	UpdateTranslationsMaxSize = 1677721600

	maxTranslations    = 4096000
	maxTranslationSize = 4096000
)

type UpdateType byte

const (
	UpdateInit UpdateType = iota
	UpdateAddOrUpdate
	UpdateRemove
)

type UpdateTranslations struct {
	Type         UpdateType
	Translations map[string]string
}

func (*UpdateTranslations) ID() uint32 { return UpdateTranslationsID }

func (p *UpdateTranslations) Serialize() ([]byte, error) {
	if p.Type > UpdateRemove {
		return nil, fmt.Errorf("invalid translation update type %d", p.Type)
	}

	w := wire.NewWriter(UpdateTranslationsMinSize)
	w.Data[1] = byte(p.Type)
	if p.Translations != nil {
		w.Data[0] = 1
		if err := w.VarInt(len(p.Translations), maxTranslations, "Translations"); err != nil {
			return nil, err
		}
		for _, key := range slices.Sorted(maps.Keys(p.Translations)) {
			if err := w.String(key, maxTranslationSize, "Translation key"); err != nil {
				return nil, err
			}
			if err := w.String(p.Translations[key], maxTranslationSize, "Translation value"); err != nil {
				return nil, err
			}
			if len(w.Data) > UpdateTranslationsMaxSize {
				return nil, fmt.Errorf("UpdateTranslations payload exceeds %d bytes", UpdateTranslationsMaxSize)
			}
		}
	}

	return wire.Compress(w.Data, UpdateTranslationsMaxSize)
}

func (*UpdateTranslations) Deserialize(payload []byte) (packet.Packet, error) {
	raw, err := wire.Decompress(payload, UpdateTranslationsMinSize, UpdateTranslationsMaxSize)
	if err != nil {
		return nil, err
	}
	r, err := wire.NewReader(raw, UpdateTranslationsMinSize)
	if err != nil {
		return nil, err
	}
	p := &UpdateTranslations{Type: UpdateType(raw[1])}
	if p.Type > UpdateRemove {
		return nil, fmt.Errorf("invalid translation update type %d", p.Type)
	}
	if raw[0]&1 != 0 {
		count, err := r.VarInt(maxTranslations, "Translations")
		if err != nil {
			return nil, err
		}
		if count > (len(raw)-r.Pos)/2 {
			return nil, fmt.Errorf("Translations: %d entries do not fit in payload", count)
		}
		p.Translations = make(map[string]string, count)
		for range count {
			key, err := r.String(maxTranslationSize, "Translation key")
			if err != nil {
				return nil, err
			}
			value, err := r.String(maxTranslationSize, "Translation value")
			if err != nil {
				return nil, err
			}
			if _, exists := p.Translations[key]; exists {
				return nil, fmt.Errorf("duplicate translation key %q", key)
			}
			p.Translations[key] = value
		}
	}
	if err := r.Finish(); err != nil {
		return nil, err
	}
	return p, nil
}
