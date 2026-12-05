package server

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/interaction"
	"github.com/oskarscot/stillium/internal/packet/setup"
	"github.com/oskarscot/stillium/internal/packet/world"
)

const (
	localPlayerID = 1
	spawnTeleport = 1
	spawnPitch    = -0.65
)

func (p *player) beginWorldJoin(ctx context.Context) error {
	stream, err := p.conn.OpenUniStreamSync(ctx)
	if err != nil {
		return fmt.Errorf("open chunks stream: %w", err)
	}
	p.chunks = stream
	p.world = p.server.worldTemplate.newWorld()

	if err := p.writePacket(world.JoinWorld(p.world.id, p.world.template.minSectionY, p.world.template.maxSectionY)); err != nil {
		return fmt.Errorf("send JoinWorld: %w", err)
	}
	p.handler = p.worldHandler(p.waitForChunks)
	p.server.logger.Debug().Str("world", p.world.id.String()).Int64("stream", int64(stream.StreamID())).Msg("sent world join")
	return nil
}

func (p *player) waitForChunks(ctx context.Context, pkt packet.Packet) error {
	ready, ok := pkt.(*world.ClientReady)
	if !ok || !ready.ReadyForChunks || ready.ReadyForGameplay {
		return nil
	}

	playerState, err := p.model.InitialState(
		localPlayerID,
		p.world.template.spawn,
		spawnPitch,
		p.skin,
	)
	if err != nil {
		return fmt.Errorf("encode initial player state: %w", err)
	}
	inventory, err := world.EmptyInventory()
	if err != nil {
		return fmt.Errorf("encode initial inventory: %w", err)
	}
	packets := []packet.Packet{
		packet.Raw{PacketID: 160, Payload: binary.LittleEndian.AppendUint32(nil, 1)}, // packet SetEntitySeed
		world.SetClientID(localPlayerID),
		world.AdventureMode(),
		world.MovementSettings(),
		world.EnableCameraSwitching(),
		inventory,
		&world.ActiveSlot{Section: world.HotbarSectionID, Slot: p.hotbarSlot},
		&world.ActiveSlot{Section: -5, Slot: -1},
		&world.ActiveSlot{Section: -8, Slot: -1},
		world.ShowBasicHUD(),
		packet.Raw{PacketID: 30, Payload: binary.LittleEndian.AppendUint32(nil, math.Float32bits(1))}, // packet SetTimeDilation
		packet.Raw{PacketID: 29, Payload: binary.LittleEndian.AppendUint32(nil, worldTicksPerSecond)}, // packet SetUpdateRate
		packet.Raw{PacketID: 185, Payload: []byte{0, 0, 0, 0, 255, 255, 255, 255, 0}},                 // packet WorldGameplayConfig
		playerState,
	}
	packets = append(packets, world.DaylightPackets()...)
	for _, pkt := range packets {
		if err := p.writePacket(pkt); err != nil {
			return fmt.Errorf("send world join packet %d: %w", pkt.ID(), err)
		}
	}
	stopChunkWrite := context.AfterFunc(ctx, func() {
		p.chunks.SetWriteDeadline(time.Now())
	})
	defer stopChunkWrite()
	if err := writePacketTo(p.chunks, &setup.ViewRadius{Value: world.ChunkWidth}); err != nil {
		return fmt.Errorf("send world view radius: %w", err)
	}
	for _, pkt := range p.world.template.terrain {
		if err := writePacketTo(p.chunks, pkt); err != nil {
			return fmt.Errorf("send terrain packet %d: %w", pkt.ID(), err)
		}
	}

	p.handler = p.worldHandler(p.waitForGameplay)
	p.server.logger.Debug().Msg("sent world terrain")
	return nil
}

func (p *player) waitForGameplay(_ context.Context, pkt packet.Packet) error {
	ready, ok := pkt.(*world.ClientReady)
	if !ok || !ready.ReadyForGameplay {
		return nil
	}

	if err := p.writePacket(world.ClientTeleport(spawnTeleport, p.world.template.spawn, spawnPitch)); err != nil {
		return fmt.Errorf("send spawn teleport: %w", err)
	}
	p.handler = p.worldHandler(p.waitForSpawnAck)
	p.server.logger.Debug().Msg("sent world spawn")
	return nil
}

func (p *player) waitForSpawnAck(_ context.Context, pkt packet.Packet) error {
	movement, ok := pkt.(*world.ClientMovement)
	if !ok || movement.TeleportAckID == nil || *movement.TeleportAckID != spawnTeleport {
		return nil
	}
	pos := movement.AbsolutePosition
	spawn := p.world.template.spawn
	if pos == nil || !(math.Abs(pos.X-spawn.X) < 0.5 && math.Abs(pos.Y-spawn.Y) < 0.5 && math.Abs(pos.Z-spawn.Z) < 0.5) {
		return nil
	}
	p.server.logger.Info().Str("username", p.Username).Str("world", p.world.id.String()).Float64("x", pos.X).Float64("y", pos.Y).Float64("z", pos.Z).Bool("onGround", movement.OnGround).Msg("player spawned in world")
	p.transform = Transform{Position: *pos, onGround: movement.OnGround}
	p.handler = p.worldHandler(p.playHandler)
	return nil
}

func (p *player) worldHandler(next func(context.Context, packet.Packet) error) func(context.Context, packet.Packet) error {
	return func(ctx context.Context, pkt packet.Packet) error {
		if pkt.ID() == world.RequestNoClipID {
			// collision stays enabled in the limbo world
			return p.writePacket(packet.Raw{PacketID: world.SetNoClipID, Payload: []byte{0}})
		}
		return next(ctx, pkt)
	}
}

func (p *player) playHandler(ctx context.Context, pkt packet.Packet) error {
	switch pkt := pkt.(type) {
	case *interaction.SyncChains:
		for _, swap := range pkt.HotbarSwaps {
			previous := p.hotbarSlot
			if err := p.setHotbarSlot(swap.TargetSlot); err != nil {
				return err
			}
			swap.TargetSlot = p.hotbarSlot
			if err := p.writePacket(interaction.FinishHotbarSwap(swap, previous)); err != nil {
				return fmt.Errorf("finish hotbar swap: %w", err)
			}
		}
	case *world.ActiveSlot:
		if pkt.Section == world.HotbarSectionID {
			return p.setHotbarSlot(pkt.Slot)
		}
	case *world.ClientMovement:
		p.server.worldTicks.recordMovement(ctx, p, pkt)
	}
	return nil
}

func (p *player) setHotbarSlot(slot int32) error {
	if slot >= 0 && slot < world.HotbarSize {
		p.hotbarSlot = slot
	}
	if err := p.writePacket(&world.ActiveSlot{Section: world.HotbarSectionID, Slot: p.hotbarSlot}); err != nil {
		return fmt.Errorf("send active hotbar slot: %w", err)
	}
	return nil
}
