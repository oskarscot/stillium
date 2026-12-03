package server

import (
	"context"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/auth"
)

func (c *clientConn) HandshakeHandler(ctx context.Context, p packet.Packet) error {
	connect, ok := p.(*auth.Connect)
	if !ok {
		c.conn.CloseWithError(0, fmt.Sprintf("unexpected packet %T during handshake", p))
		return fmt.Errorf("unexpected packet %T during handshake", p)
	}

	logger.Trace().Msg(fmt.Sprintf("crc=%d build-number=%d version=%s", connect.Crc, connect.BuildNumber, connect.ClientVersion))

	c.handler = c.AuthenticationHandler
	return nil
}
