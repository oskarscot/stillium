package server

import (
	"context"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/assets"
	"github.com/oskarscot/stillium/internal/packet/setup"
)

func (p *player) beginSetup() error {
	if err := p.writePacket(p.server.commonAssets.catalog); err != nil {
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

	p.handler = p.SetupHandler
	p.server.logger.Info().Str("username", p.Username).Str("uuid", p.UUID).Msg("player authentication complete")
	return nil
}

func (p *player) SetupHandler(ctx context.Context, pkt packet.Packet) error {
	switch pkt := pkt.(type) {
	case *setup.ViewRadius:
		p.server.logger.Trace().Int32("blocks", pkt.Value).Msg("client view radius")
	case *setup.RequestAssets:
		if p.setupAssetsSent {
			return fmt.Errorf("duplicate RequestAssets")
		}
		if err := p.sendSetupAssets(ctx, pkt.Assets); err != nil {
			return err
		}
		p.setupAssetsSent = true
	case *setup.SetupFinalize:
		if !p.setupAssetsSent {
			return fmt.Errorf("SetupFinalize received before setup assets were sent")
		}
		return p.beginWorldJoin(ctx)
	}
	return nil
}

func (p *player) sendSetupAssets(ctx context.Context, requested []setup.Asset) error {
	files, err := p.server.commonAssets.requestedFiles(requested)
	if err != nil {
		return err
	}
	p.server.logger.Debug().Int("files", len(files)).Msg("client requested common assets")
	if len(files) != 0 {
		buffer := make([]byte, setup.AssetPartSize)
		for _, file := range files {
			if err := file.send(ctx, p.writePacket, buffer); err != nil {
				return fmt.Errorf("send common asset %q: %w", file.asset.Name, err)
			}
		}
		if err := p.writePacket(setup.RebuildCommonAssets()); err != nil {
			return fmt.Errorf("request common asset rebuild: %w", err)
		}
	}

	for _, initPacket := range assets.EmptyInitPackets() {
		for _, populated := range p.server.worldTemplate.registries {
			if populated.ID() == initPacket.ID() {
				initPacket = populated
				break
			}
		}
		if err := p.writePacket(initPacket); err != nil {
			return fmt.Errorf("send registry init packet %d: %w", initPacket.ID(), err)
		}
	}
	return p.writePacket(&setup.WorldLoadFinished{})
}
