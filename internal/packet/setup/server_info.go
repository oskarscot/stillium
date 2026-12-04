package setup

import (
	"encoding/binary"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	ServerInfoID      = 223
	ServerInfoMinSize = 17
	ServerInfoMaxSize = 32769058

	maxServerInfoStringSize = 4096000
)

type ServerInfo struct {
	ServerName     *string
	Motd           *string
	MaxPlayers     int32
	FallbackServer *packet.HostAddress
}

func (*ServerInfo) ID() uint32 { return ServerInfoID }

func (p *ServerInfo) Serialize() ([]byte, error) {
	w := wire.NewWriter(ServerInfoMinSize)
	binary.LittleEndian.PutUint32(w.Data[1:5], uint32(p.MaxPlayers))

	if err := w.OptionalString(5, 0, maxServerInfoStringSize, "ServerName", p.ServerName); err != nil {
		return nil, err
	}
	if err := w.OptionalString(9, 1, maxServerInfoStringSize, "Motd", p.Motd); err != nil {
		return nil, err
	}
	w.Field(13, 2, p.FallbackServer != nil)
	if p.FallbackServer != nil {
		if err := w.HostAddress(p.FallbackServer, "FallbackServer"); err != nil {
			return nil, err
		}
	}

	return w.Data, nil
}

func (*ServerInfo) Deserialize(payload []byte) (packet.Packet, error) {
	if len(payload) > ServerInfoMaxSize {
		return nil, fmt.Errorf("ServerInfo payload exceeds %d bytes", ServerInfoMaxSize)
	}
	r, err := wire.NewReader(payload, ServerInfoMinSize)
	if err != nil {
		return nil, err
	}

	p := &ServerInfo{MaxPlayers: int32(binary.LittleEndian.Uint32(payload[1:5]))}
	p.ServerName, err = r.OptionalString(5, 0, maxServerInfoStringSize, "ServerName")
	if err != nil {
		return nil, err
	}
	p.Motd, err = r.OptionalString(9, 1, maxServerInfoStringSize, "Motd")
	if err != nil {
		return nil, err
	}
	hasFallback, err := r.Field(13, 2, "FallbackServer")
	if err != nil {
		return nil, err
	}
	if hasFallback {
		p.FallbackServer, err = r.HostAddress("FallbackServer")
		if err != nil {
			return nil, err
		}
	}
	if err := r.Finish(); err != nil {
		return nil, err
	}

	return p, nil
}
