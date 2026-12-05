package world

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const maxAnimationFieldSize = 4096000

type AnimationSet struct {
	Animations         []AnimationClip
	NextAnimationDelay AnimationDelay
}

type AnimationDelay struct {
	Min, Max float32
}

type AnimationClip struct {
	Path              string `json:"Animation"`
	Speed             float32
	BlendingDuration  float32
	Looping           bool
	Weight            float32
	FootstepIntervals []int32
	PassiveLoopCount  int32
}

func appendAnimationSets(w *wire.Writer, sets map[string]AnimationSet) error {
	if err := w.VarInt(len(sets), maxAnimationFieldSize, "Animation sets"); err != nil {
		return err
	}
	names := make([]string, 0, len(sets))
	for name := range sets {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := w.String(name, maxAnimationFieldSize, "Animation set key"); err != nil {
			return err
		}
		var err error
		w.Data, err = sets[name].appendTo(w.Data, name)
		if err != nil {
			return fmt.Errorf("encode animation set %q: %w", name, err)
		}
	}
	return nil
}

func (s AnimationSet) appendTo(data []byte, name string) ([]byte, error) {
	w := wire.AppendWriter(data, 17)
	w.Header()[0] = 1 // a next-animation delay is present
	copy(w.Header()[1:9], floatPayload(s.NextAnimationDelay.Min, s.NextAnimationDelay.Max))
	if err := w.OptionalString(9, 1, maxAnimationFieldSize, "Animation set ID", &name); err != nil {
		return nil, err
	}
	w.Field(13, 2, true)
	if err := w.VarInt(len(s.Animations), maxAnimationFieldSize, "Animations"); err != nil {
		return nil, err
	}
	for _, clip := range s.Animations {
		var err error
		w.Data, err = clip.appendTo(w.Data)
		if err != nil {
			return nil, err
		}
	}
	return w.Data, nil
}

func (a AnimationClip) appendTo(data []byte) ([]byte, error) {
	w := wire.AppendWriter(data, 30)
	copy(w.Header()[1:9], floatPayload(a.Speed, a.BlendingDuration))
	if a.Looping {
		w.Header()[9] = 1
	}
	binary.LittleEndian.PutUint32(w.Header()[10:14], math.Float32bits(a.Weight))
	// sound event index zero is the silent entry in the limbo registry
	binary.LittleEndian.PutUint32(w.Header()[18:22], uint32(a.PassiveLoopCount))
	if err := w.OptionalString(22, 0, maxAnimationFieldSize, "Animation path", &a.Path); err != nil {
		return nil, err
	}
	w.Field(26, -1, true)
	if err := w.VarInt(len(a.FootstepIntervals), maxAnimationFieldSize, "Footstep intervals"); err != nil {
		return nil, err
	}
	for _, interval := range a.FootstepIntervals {
		w.Data = binary.LittleEndian.AppendUint32(w.Data, uint32(interval))
	}
	return w.Data, nil
}
