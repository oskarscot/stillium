package world

import (
	"encoding/binary"
	"math"

	"github.com/oskarscot/stillium/internal/packet"
)

const UpdateMovementSettingsID = 110

// supplies basic player physics for the client in the limbo world
func MovementSettings() packet.Raw {
	var data [259]byte
	values := []struct {
		offset int
		value  float32
	}{
		{0, 68},     // mass
		{4, 0.5},    // drag coefficient
		{9, 0.242},  // velocity resistance
		{13, 11.8},  // jump force
		{17, 10},    // swim jump force
		{21, 0.3},   // jump buffer duration
		{25, 3},     // jump buffer max y velocity
		{29, 0.1},   // acceleration
		{33, 0.96},  // air drag min
		{37, 0.995}, // air drag max
		{41, 6},     // air drag min speed
		{45, 10},    // air drag max speed
		{49, 0.02},  // air friction min
		{53, 0.045}, // air friction max
		{57, 6},     // air friction min speed
		{61, 10},    // air friction max speed
		{65, 1},     // air speed multiplier
		{73, 3},     // air control max speed
		{81, 3.13},  // air control max multiplier
		{85, 1.05},  // combo air speed multiplier
		{89, 5.5},   // base speed
		{117, 1000}, // max speed multiplier
		{121, 0.1},  // min speed multiplier
		{125, 0.5},  // wish direction gravity x
		{129, 0.5},  // wish direction gravity y
		{133, 0.5},  // wish direction weight x
		{137, 0.5},  // wish direction weight y
		{142, 0.04}, // collision expulsion force
		{146, 0.3},  // forward walk speed multiplier
		{150, 0.3},  // backward walk speed multiplier
		{154, 0.3},  // strafe walk speed multiplier
		{158, 1},    // forward run speed multiplier
		{162, 0.65}, // backward run speed multiplier
		{166, 0.8},  // strafe run speed multiplier
		{170, 0.55}, // forward crouch speed multiplier
		{174, 0.4},  // backward crouch speed multiplier
		{178, 0.45}, // strafe crouch speed multiplier
		{182, 1.65}, // forward sprint speed multiplier
		{186, 35},   // variable jump fall force
		{190, 0.6},  // fall effect duration
		{194, 7},    // fall jump force
		{198, 0.1},  // fall momentum loss
		{251, 30},   // max slope angle degrees
		{255, 15},   // max wall angle degrees
	}
	for _, v := range values {
		binary.LittleEndian.PutUint32(data[v.offset:], math.Float32bits(v.value))
	}
	return packet.Raw{PacketID: UpdateMovementSettingsID, Payload: data[:]}
}
