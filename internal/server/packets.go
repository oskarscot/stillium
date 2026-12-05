package server

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/auth"
	"github.com/oskarscot/stillium/internal/packet/connection"
	"github.com/oskarscot/stillium/internal/packet/interaction"
	"github.com/oskarscot/stillium/internal/packet/setup"
	"github.com/oskarscot/stillium/internal/packet/world"
)

const (
	packetHeaderSize = 8

	// bound memory use for incoming compressed asset lists
	requestAssetsLimit = 32 << 20
)

func newPacketRegistry() *packet.Registry {
	registry := packet.NewRegistry()
	registry.RegisterPacket(auth.ConnectID, auth.ConnectMinSize, auth.ConnectMaxSize, (&auth.Connect{}).Deserialize)
	registry.RegisterPacket(auth.AuthTokenID, auth.TokenPacketMinSize, auth.AuthTokenMaxSize, (&auth.AuthToken{}).Deserialize)
	registry.RegisterPacket(auth.PasswordResponseID, auth.PasswordResponseMinSize, auth.PasswordResponseMaxSize, (&auth.PasswordResponse{}).Deserialize)
	registry.RegisterPacket(connection.ClientDisconnectID, connection.ClientDisconnectSize, connection.ClientDisconnectSize, (&connection.ClientDisconnect{}).Deserialize)
	registry.RegisterPacket(setup.RequestAssetsID, setup.RequestAssetsMinSize, requestAssetsLimit, func(payload []byte) (packet.Packet, error) {
		return setup.DecodeRequestAssets(payload, requestAssetsLimit)
	})
	registry.RegisterPacket(setup.ViewRadiusID, setup.ViewRadiusSize, setup.ViewRadiusSize, (&setup.ViewRadius{}).Deserialize)
	registry.RegisterPacket(setup.SetupFinalizeID, setup.SetupFinalizeSize, setup.SetupFinalizeSize, (&setup.SetupFinalize{}).Deserialize)

	registry.RegisterPacket(world.ClientReadyID, world.ClientReadySize, world.ClientReadySize, (&world.ClientReady{}).Deserialize)
	registry.RegisterPacket(world.ClientMovementID, world.ClientMovementSize, world.ClientMovementSize, (&world.ClientMovement{}).Deserialize)
	registry.RegisterPacket(world.SetActiveSlotID, world.SetActiveSlotSize, world.SetActiveSlotSize, (&world.ActiveSlot{}).Deserialize)
	registry.RegisterPacket(interaction.SyncChainsID, interaction.SyncChainsMinSize, interaction.SyncChainsMaxSize, (&interaction.SyncChains{}).Deserialize)

	registerRaw := func(id uint32, minSize, maxSize int) {
		registry.RegisterPacket(id, minSize, maxSize, (packet.Raw{PacketID: id}).Deserialize)
	}
	registerRaw(world.RequestNoClipID, world.RequestNoClipSize, world.RequestNoClipSize)
	registerRaw(116, 14, 14)  // packet SyncPlayerPreferences
	registerRaw(204, 1, 1)    // packet ClientOpenWindow
	registerRaw(202, 4, 4)    // packet CloseWindow
	registerRaw(211, 1, 1026) // packet ChatMessage
	registerRaw(243, 1, 1)    // packet UpdateWorldMapVisible
	return registry
}

func (c *clientConn) readPacket() (packet.Packet, error) {
	var header [packetHeaderSize]byte
	if _, err := io.ReadFull(c.stream, header[:]); err != nil {
		return nil, fmt.Errorf("read packet header: %w", err)
	}
	payloadLength := binary.LittleEndian.Uint32(header[:4])
	packetID := binary.LittleEndian.Uint32(header[4:])

	c.server.logger.Trace().
		Uint32("packetID", packetID).
		Int64("stream", int64(c.stream.StreamID())).
		Uint32("payloadLength", payloadLength).
		Msg("received packet")

	definition, err := c.server.packetRegistry.GetPacket(packetID)
	if err != nil {
		return nil, fmt.Errorf("packet cannot be handled: %w", err)
	}
	if c.player == nil {
		switch packetID {
		case setup.RequestAssetsID, setup.ViewRadiusID, setup.SetupFinalizeID:
			return nil, fmt.Errorf("received setup packet %d before authentication", packetID)
		}
	}
	if payloadLength < uint32(definition.MinSize) || payloadLength > uint32(definition.MaxSize) {
		return nil, fmt.Errorf("invalid size for packet: %d", packetID)
	}

	payload := make([]byte, int(payloadLength))
	if _, err := io.ReadFull(c.stream, payload); err != nil {
		return nil, fmt.Errorf("read payload: %w", err)
	}
	decoded, err := definition.Decoder(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to decode packet %d: %w", packetID, err)
	}
	return decoded, nil
}

func (c *clientConn) writePacket(p packet.Packet) error {
	return writePacketTo(c.stream, p)
}

func writePacketTo(stream io.Writer, p packet.Packet) error {
	payload, err := p.Serialize()
	if err != nil {
		return err
	}

	frame := make([]byte, packetHeaderSize+len(payload))
	binary.LittleEndian.PutUint32(frame[0:4], uint32(len(payload)))
	binary.LittleEndian.PutUint32(frame[4:packetHeaderSize], p.ID())
	copy(frame[packetHeaderSize:], payload)

	n, err := stream.Write(frame)
	if err != nil {
		return err
	}
	if n != len(frame) {
		return io.ErrShortWrite
	}
	return nil
}
