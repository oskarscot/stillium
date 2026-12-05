package server

import (
	"context"
	"encoding/binary"
	"io"
	"time"

	"github.com/oskarscot/stillium/internal/auth"
	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/connection"
	"github.com/oskarscot/stillium/internal/packet/message"
	"github.com/quic-go/quic-go"
)

type DisconnectErrorCode int

const (
	DisconnectNoError DisconnectErrorCode = iota
	DisconnectRateLimited
	DisconnectAuthFailed
	DisconnectInvalidVersion
	DisconnectTimeout
	DisconnectClientOutdated
	DisconnectServerOutdated
	DisconnectCrash
)

type clientConn struct {
	conn              *quic.Conn
	stream            *quic.Stream
	handler           func(ctx context.Context, p packet.Packet) error
	server            *Server
	serverFingerprint string
	pendingIdentity   auth.PlayerIdentity
	authenticated     bool
}

func (c *clientConn) Disconnect(msg message.FormattedMessage, cause DisconnectErrorCode) error {
	if err := c.writePacket(&connection.ServerDisconnect{
		Reason: &msg,
		Type:   connection.Disconnect,
	}); err != nil {
		return err
	}

	if err := c.stream.Close(); err != nil {
		return err
	}

	select {
	case <-c.conn.Context().Done():
		return nil
	case <-time.After(time.Second):
		return c.conn.CloseWithError(quic.ApplicationErrorCode(cause), "")
	}
}
func (c *clientConn) writePacket(p packet.Packet) error {
	return writePacketTo(c.stream, p)
}

func writePacketTo(stream io.Writer, p packet.Packet) error {
	payload, err := p.Serialize()
	if err != nil {
		return err
	}

	frame := make([]byte, 8+len(payload))
	binary.LittleEndian.PutUint32(frame[0:4], uint32(len(payload)))
	binary.LittleEndian.PutUint32(frame[4:8], p.ID())
	copy(frame[8:], payload)

	n, err := stream.Write(frame)
	if err != nil {
		return err
	}
	if n != len(frame) {
		return io.ErrShortWrite
	}
	return nil
}
