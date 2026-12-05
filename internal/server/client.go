package server

import (
	"context"
	"fmt"
	"time"

	"github.com/oskarscot/stillium/internal/auth"
	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/connection"
	"github.com/oskarscot/stillium/internal/packet/message"
	"github.com/quic-go/quic-go"
)

const (
	loginTimeout      = 30 * time.Second
	disconnectTimeout = time.Second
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
	player            *player
}

func (c *clientConn) run(serverCtx context.Context) error {
	defer c.conn.CloseWithError(0, "")

	ctx, cancel := context.WithCancel(serverCtx)
	defer cancel()
	stopPeerClose := context.AfterFunc(c.conn.Context(), cancel)
	defer stopPeerClose()

	loginCtx, finishLogin := context.WithTimeout(ctx, loginTimeout)
	defer finishLogin()

	log := c.server.logger
	log.Trace().Str("address", c.conn.RemoteAddr().String()).Msg("starting new connection")

	stream, err := c.conn.AcceptStream(loginCtx)
	if err != nil {
		return err
	}
	deadline, _ := loginCtx.Deadline()
	if err := stream.SetDeadline(deadline); err != nil {
		return fmt.Errorf("set authentication deadline: %w", err)
	}
	c.stream = stream
	c.handler = c.HandshakeHandler

	finishShutdown := c.watchShutdown(serverCtx)
	defer func() {
		cancel()
		finishShutdown()
		if p := c.player; p != nil {
			c.server.worldTicks.removePlayer(p)
			log.Info().Str("username", p.Username).Str("uuid", p.UUID).Msg("player disconnected")
		}
	}()

	handlerCtx := loginCtx
	for ctx.Err() == nil {
		pkt, err := c.readPacket()
		if err != nil {
			return err
		}
		if disconnect, ok := pkt.(*connection.ClientDisconnect); ok {
			log.Trace().Uint8("reason", uint8(disconnect.Reason)).Uint8("type", uint8(disconnect.Type)).Msg("client disconnected")
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := c.handler(handlerCtx, pkt); err != nil {
			return err
		}
		if handlerCtx == loginCtx && c.player != nil {
			finishLogin()
			handlerCtx = ctx
		}
	}
	return nil
}

func (c *clientConn) watchShutdown(ctx context.Context) func() {
	deadlines := make(chan time.Time, 1)
	stop := context.AfterFunc(ctx, func() {
		// wake the packet loop so the connection handler can send the final packet
		now := time.Now()
		deadline := now.Add(disconnectTimeout)
		c.stream.SetWriteDeadline(deadline)
		c.stream.SetReadDeadline(now)
		deadlines <- deadline
	})
	return func() {
		if stop() {
			return
		}
		deadline := <-deadlines
		if c.conn.Context().Err() != nil {
			return
		}
		reason := message.Translation("client.general.disconnect.serverShuttingDown")
		if err := c.disconnect(reason, DisconnectNoError, deadline); err != nil {
			c.server.logger.Debug().Err(err).Str("address", c.conn.RemoteAddr().String()).Msg("shutdown notification interrupted")
		}
	}
}

func (c *clientConn) Disconnect(msg message.FormattedMessage, cause DisconnectErrorCode) error {
	return c.disconnect(msg, cause, time.Now().Add(disconnectTimeout))
}

func (c *clientConn) disconnect(msg message.FormattedMessage, cause DisconnectErrorCode, deadline time.Time) error {
	if err := c.stream.SetWriteDeadline(deadline); err != nil {
		return err
	}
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
	case <-time.After(time.Until(deadline)):
		return c.conn.CloseWithError(quic.ApplicationErrorCode(cause), "")
	}
}
