package world

import (
	"encoding/binary"
	"math"

	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

func initialPlayerStats() []byte {
	stats := []struct {
		index uint32
		value float32
	}{
		{2, 10},  // stamina
		{9, 100}, // health
	}
	data := []byte{8, byte(len(stats))} // an EntityStatsUpdate
	for _, stat := range stats {
		data = binary.LittleEndian.AppendUint32(data, stat.index)
		data = append(data, 1) // one operation for this stat
		update := wire.AppendWriter(data, 21)
		update.Header()[1] = 0 // init operation
		binary.LittleEndian.PutUint32(update.Header()[3:7], math.Float32bits(stat.value))
		update.Field(13, -1, false)
		update.Field(17, -1, false)
		data = update.Data
	}
	return data
}
