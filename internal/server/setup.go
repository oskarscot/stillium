package server

import (
	"context"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/assets"
	"github.com/oskarscot/stillium/internal/packet/setup"
)

func (p *player) beginSetup() error {
	if err := p.writePacket(&setup.WorldSettings{RequiredAssets: []setup.Asset{}}); err != nil {
		return fmt.Errorf("send WorldSettings: %w", err)
	}

	serverName := "Stillium"
	motd := "Stillium Limbo"
	if err := p.writePacket(&setup.ServerInfo{
		ServerName:     &serverName,
		Motd:           &motd,
		MaxPlayers:     100,
		FallbackServer: nil,
	}); err != nil {
		return fmt.Errorf("send ServerInfo: %w", err)
	}

	p.authenticated = true
	p.handler = p.SetupHandler
	logger.Info().Str("username", p.Username).Str("uuid", p.UUID).Msg("player authentication complete")
	return nil
}

func (p *player) SetupHandler(_ context.Context, pkt packet.Packet) error {
	switch pkt := pkt.(type) {
	case *setup.ViewRadius:
		logger.Trace().Int32("blocks", pkt.Value).Msg("client view radius")
	case *setup.RequestAssets:
		for _, initPacket := range assets.EmptyInitPackets() {
			if err := p.writePacket(initPacket); err != nil {
				return fmt.Errorf("send registry init packet %d: %w", initPacket.ID(), err)
			}
		}
		return p.writePacket(&setup.WorldLoadFinished{})
	case *setup.SetupFinalize:

	}
	return nil
}
