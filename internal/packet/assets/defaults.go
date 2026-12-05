package assets

import (
	"encoding/binary"
	"math"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const DefaultReticleTexture = "UI/Reticles/Default.png"

// builds the baseline asset registries the client needs on join
func DefaultRegistries(fallbackTexture, categoryIcon string) ([]packet.Packet, error) {
	statEntries, err := platformStats()
	if err != nil {
		return nil, err
	}
	environment := namedEntry(16, 4, 1, "Unknown")
	environment.Header()[0] |= 1 // the default environment has a water tint
	environment.Header()[1], environment.Header()[2], environment.Header()[3] = 255, 255, 255
	weather := platformWeather("Unknown")
	daylight := platformWeather("Zone1_Sunny")

	// movement and inventory look up sound events even when a set has no sounds
	blockSounds := namedEntry(17, 9, 1, "Empty")
	blockSounds.Field(13, 2, true)
	blockSounds.Data = append(blockSounds.Data, 0)
	itemSounds := namedEntry(9, 1, 0, "Empty")
	itemSounds.Field(5, 1, true)
	itemSounds.Data = append(itemSounds.Data, 0)

	silent := namedEntry(47, 31, 0, "EMPTY")
	binary.LittleEndian.PutUint32(silent.Header()[5:9], math.Float32bits(1))
	audio := namedEntry(25, 13, 0, "Default")
	binary.LittleEndian.PutUint32(audio.Header()[1:5], math.Float32bits(1))

	reticle := namedEntry(17, 1, 0, "Default")
	reticle.Field(5, 1, true)
	reticle.Data = append(reticle.Data, 1)
	if err := reticle.String(DefaultReticleTexture, 4096000, "Default reticle texture"); err != nil {
		return nil, err
	}

	var fluids [][]byte
	for _, name := range []string{"Empty", "Unknown"} {
		fluid := namedEntry(47, 23, 2, name)
		binary.LittleEndian.PutUint32(fluid.Header()[1:5], 8)
		fluid.Header()[5] = 1
		fluid.Field(27, 3, true)
		fluid.Data = append(fluid.Data, 1)
		if err := appendCubeTexture(fluid, uniformCubeTexture(fallbackTexture)); err != nil {
			return nil, err
		}
		fluid.Field(31, 4, true)
		fluid.Data = append(fluid.Data, 1, 0)
		fluids = append(fluids, fluid.Data)
	}

	fluidFX := namedEntry(69, 61, 4, "Empty")
	fluidFX.Header()[0] |= 7 // fog color, fog distance, and color filter
	for _, offset := range []int{3, 4, 5, 22, 23, 24} {
		fluidFX.Header()[offset] = 255
	}
	binary.LittleEndian.PutUint32(fluidFX.Header()[10:14], math.Float32bits(128))
	binary.LittleEndian.PutUint32(fluidFX.Header()[25:29], math.Float32bits(1))

	collisionSoft := []byte{0, 0, 0, 128, 63, 2}
	collisionHard := []byte{1, 0, 0, 128, 63, 3}
	collisionFixed := []byte{1, 0, 0, 128, 63, 2}
	ui := make([]byte, 51)                      // the required animation event array is empty
	binary.LittleEndian.PutUint32(ui[10:14], 9) // health

	definitions := []struct {
		id      uint32
		flags   *byte
		entries [][]byte
	}{
		{id: 42, entries: [][]byte{blockSounds.Data}},
		{id: 43, entries: [][]byte{itemSounds.Data}},
		{id: 47, entries: [][]byte{weather.Data, daylight.Data}},
		{id: 57, entries: [][]byte{reticle.Data}},
		{id: 61, flags: new(byte), entries: [][]byte{environment.Data}},
		{id: 62, entries: [][]byte{namedEntry(46, 22, 1, "Empty").Data}},
		{id: 63, entries: [][]byte{fluidFX.Data}},
		{id: 65, entries: [][]byte{silent.Data}},
		{id: 72, entries: statEntries},
		{id: 73, entries: [][]byte{ui}},
		{id: 74, entries: [][]byte{collisionSoft, collisionHard, collisionFixed}},
		{id: 75, entries: [][]byte{make([]byte, 12)}},
		{id: 80, entries: [][]byte{audio.Data}},
		{id: 83, entries: fluids},
		{id: 87, entries: [][]byte{namedEntry(17, -1, 0, "EMPTY").Data}},
	}

	packets := make([]packet.Packet, 0, len(definitions))
	for _, definition := range definitions {
		raw := []byte{1, byte(UpdateInit)}
		raw = binary.LittleEndian.AppendUint32(raw, uint32(len(definition.entries)))
		if definition.flags != nil {
			raw = append(raw, *definition.flags)
		}
		raw = binary.AppendUvarint(raw, uint64(len(definition.entries)))
		for id, record := range definition.entries {
			raw = binary.LittleEndian.AppendUint32(raw, uint32(id))
			raw = append(raw, record...)
		}
		pkt, err := registryPacket(definition.id, raw)
		if err != nil {
			return nil, err
		}
		packets = append(packets, pkt)
	}
	// even with no actions, the player's unarmed interaction table must exist
	unarmedInteractions, err := registryPacket(68, []byte{1, byte(UpdateInit), 0})
	if err != nil {
		return nil, err
	}
	packets = append(packets, unarmedInteractions)
	categories, err := defaultCategoryPackets(categoryIcon)
	if err != nil {
		return nil, err
	}
	return append(packets, categories...), nil
}

func platformWeather(name string) *wire.Writer {
	weather := namedEntry(126, 30, 2, name)
	weather.Header()[0] |= 1 // fog bounds
	binary.LittleEndian.PutUint32(weather.Header()[4:8], math.Float32bits(80))
	binary.LittleEndian.PutUint32(weather.Header()[8:12], math.Float32bits(256))

	// each curve is constant throughout the day. The time keys are in hours
	curves := []struct {
		slot, bit int
		value     []byte
	}{
		{54, 8, []byte{255, 249, 237}},       // sunlight
		{58, 9, []byte{255, 74, 126, 191}},   // sky zenith
		{62, 10, []byte{255, 149, 190, 222}}, // sky horizon
		{66, 11, []byte{255, 149, 190, 222}}, // sunset sky
		{70, 12, []byte{255, 248, 235}},      // sun
		{94, 18, []byte{149, 190, 222}},      // fog
		{114, 23, []byte{255, 255, 255}},     // neutral color filter
	}
	for _, curve := range curves {
		weather.Field(curve.slot, curve.bit, true)
		weather.Data = append(weather.Data, 2)
		for _, hour := range [...]float32{0, 24} {
			weather.Data = binary.LittleEndian.AppendUint32(weather.Data, math.Float32bits(hour))
			weather.Data = append(weather.Data, curve.value...)
		}
	}
	return weather
}

func platformStats() ([][]byte, error) {
	stats := []struct {
		name       string
		value, min float32
		maximum    float32
	}{
		{"Unknown", 0, 0, 0},
		{"StaminaRegenDelay", 0, -60, 0},
		{"Stamina", 10, -4, 10},
		{"SignatureEnergy", 0, 0, 0},
		{"SignatureCharges", 0, 0, 100},
		{"Oxygen", 100, 0, 100},
		{"Mana", 100, 0, 100},
		{"MagicCharges", 0, 0, 0},
		{"Immunity", 0, 0, 100},
		{"Health", 100, 0, 100},
		{"GlidingActive", 0, 0, 1},
		{"DeployablePreview", 0, 0, 1},
		{"Ammo", 0, 0, 0},
	}
	entries := make([][]byte, 0, len(stats))
	for _, stat := range stats {
		entry := namedEntry(27, 15, 0, stat.name)
		binary.LittleEndian.PutUint32(entry.Header()[1:5], math.Float32bits(stat.value))
		binary.LittleEndian.PutUint32(entry.Header()[5:9], math.Float32bits(stat.min))
		binary.LittleEndian.PutUint32(entry.Header()[9:13], math.Float32bits(stat.maximum))
		entries = append(entries, entry.Data)
	}
	return entries, nil
}

// namedEntry creates a small registry record with an optional name and absent trailing fields
func namedEntry(size, firstOffset, nameBit int, name string) *wire.Writer {
	w := wire.NewWriter(size)
	if firstOffset >= 0 {
		for slot := firstOffset; slot < size; slot += 4 {
			w.Field(slot, -1, false)
		}
		w.Field(firstOffset, nameBit, true)
	} else {
		w.Header()[nameBit/8] |= 1 << uint(nameBit%8)
	}
	w.Data = binary.AppendUvarint(w.Data, uint64(len(name)))
	w.Data = append(w.Data, name...)
	return w
}

// defaultCategoryPackets provides the first selectable inventory and fieldcraft categories
func defaultCategoryPackets(icon string) ([]packet.Packet, error) {
	child, err := encodeCategory("stillium.blocks", "stillium.category.blocks", icon, nil)
	if err != nil {
		return nil, err
	}
	category, err := encodeCategory("stillium", "stillium.category.platform", icon, child)
	if err != nil {
		return nil, err
	}
	raw := append([]byte{1, byte(UpdateInit), 1}, category...)
	inventory, err := registryPacket(56, raw)
	if err != nil {
		return nil, err
	}
	fieldcraft, err := registryPacket(58, raw)
	if err != nil {
		return nil, err
	}

	return []packet.Packet{inventory, fieldcraft, &UpdateTranslations{
		Type: UpdateInit,
		Translations: map[string]string{
			"stillium.category.platform": "Stillium",
			"stillium.category.blocks":   "Blocks",
		},
	}}, nil
}

func encodeCategory(id, name, icon string, child []byte) ([]byte, error) {
	w := wire.NewWriter(26)
	if err := w.OptionalString(6, 0, 4096000, "Category ID", &id); err != nil {
		return nil, err
	}
	if err := w.OptionalString(10, 1, 4096000, "Category name", &name); err != nil {
		return nil, err
	}
	if err := w.OptionalString(14, 2, 4096000, "Category icon", &icon); err != nil {
		return nil, err
	}
	w.Field(18, 3, true)
	w.Field(22, 4, false)
	if child == nil {
		w.Data = append(w.Data, 0)
	} else {
		w.Data = append(w.Data, 1)
		w.Data = append(w.Data, child...)
	}
	return w.Data, nil
}
