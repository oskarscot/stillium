package server

import (
	"context"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/auth"
	"github.com/oskarscot/stillium/internal/packet/message"
)

func (c *clientConn) HandshakeHandler(ctx context.Context, p packet.Packet) error {
	connect, ok := p.(*auth.Connect)
	if !ok {
		c.conn.CloseWithError(0, fmt.Sprintf("unexpected packet %T during handshake", p))
		return fmt.Errorf("unexpected packet %T during handshake", p)
	}

	if Crc != int(connect.Crc) {
		code := DisconnectServerOutdated
		if connect.BuildNumber < uint32(BuildNumber) {
			code = DisconnectClientOutdated
		}
		msg := message.NewBuilder().
			Text(fmt.Sprintf("Incompatible Hytale Protocol. Expected build %d", BuildNumber)).
			Build()
		return c.Disconnect(msg, code)
	}

	if connect.IdentityToken == nil || *connect.IdentityToken == "" {
		return c.Disconnect(message.Translation("client.general.disconnect.serverRequiresAuthentication"), DisconnectAuthFailed)
	}

	if len(connect.ReferralData) != 0 && (connect.ReferralSource == nil || connect.ReferralSource.Host == "") {
		return c.Disconnect(message.Translation("client.general.disconnect.referralMissingSource"), DisconnectAuthFailed)
	}

	return c.beginAuthentication(ctx, connect)
}
