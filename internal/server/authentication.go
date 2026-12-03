package server

import (
	"context"

	"github.com/oskarscot/stillium/internal/packet"
)

func (c *clientConn) AuthenticationHandler(ctx context.Context, p packet.Packet) error {
	return nil
}
