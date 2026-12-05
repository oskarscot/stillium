package server

import (
	"context"
	"fmt"
	"time"

	playerauth "github.com/oskarscot/stillium/internal/auth"
	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/auth"
	"github.com/oskarscot/stillium/internal/packet/message"
	"github.com/oskarscot/stillium/internal/packet/world"
	"github.com/oskarscot/stillium/internal/util"
)

func (c *clientConn) beginAuthentication(ctx context.Context, connect *auth.Connect) error {
	identityToken := *connect.IdentityToken
	scope := playerauth.PlayerScope
	if connect.ClientType == auth.ClientTypeEditor {
		scope = playerauth.EditorScope
	}

	identity, err := c.server.playerAuth.ValidateIdentity(ctx, identityToken, scope)
	if err != nil {
		return c.rejectAuthentication("invalidIdentityToken", err)
	}

	session := c.server.session.Snapshot()
	if session.SessionToken == "" || session.IdentityToken == "" || !session.ExpiresAt.After(time.Now()) {
		return c.rejectAuthentication("serverAuthUnavailable", nil)
	}
	grant, err := c.server.playerAuth.RequestGrant(ctx, identityToken, c.server.session.Audience(), session.SessionToken)
	if err != nil {
		return c.rejectAuthentication("authGrantFailed", err)
	}
	if err := c.writePacket(&auth.AuthGrant{
		AuthorizationGrant:  &grant,
		ServerIdentityToken: &session.IdentityToken,
	}); err != nil {
		return fmt.Errorf("send AuthGrant: %w", err)
	}

	c.pendingIdentity = identity
	c.handler = c.AuthenticationHandler
	return nil
}

func (c *clientConn) AuthenticationHandler(ctx context.Context, p packet.Packet) error {
	token, ok := p.(*auth.AuthToken)
	if !ok {
		return c.rejectAuthentication("protocol.unexpectedAuthToken", fmt.Errorf("unexpected packet %T during authentication", p))
	}
	if token.AccessToken == nil || *token.AccessToken == "" {
		return c.rejectAuthentication("invalidAccessToken", nil)
	}
	if token.ServerAuthorizationGrant == nil || *token.ServerAuthorizationGrant == "" {
		return c.rejectAuthentication("mutualAuthRequired", nil)
	}

	peerCertificates := c.conn.ConnectionState().TLS.PeerCertificates
	if len(peerCertificates) == 0 {
		return c.rejectAuthentication("invalidAccessToken", fmt.Errorf("missing QUIC peer certificate"))
	}
	peerFingerprint := util.CertificateFingerprint(peerCertificates[0])
	if err := c.server.playerAuth.ValidateAccessToken(ctx, *token.AccessToken, c.server.session.Audience(), peerFingerprint, c.pendingIdentity); err != nil {
		return c.rejectAuthentication("invalidAccessToken", err)
	}

	session := c.server.session.Snapshot()
	if session.SessionToken == "" || !session.ExpiresAt.After(time.Now()) {
		return c.rejectAuthentication("serverAuthUnavailable", nil)
	}
	serverToken, err := c.server.playerAuth.ExchangeGrant(ctx, *token.ServerAuthorizationGrant, c.serverFingerprint, session.SessionToken)
	if err != nil {
		return c.rejectAuthentication("serverAuthFailed", err)
	}
	if err := c.writePacket(&auth.ServerAuthToken{ServerAccessToken: &serverToken}); err != nil {
		return fmt.Errorf("send ServerAuthToken: %w", err)
	}

	if err := c.stream.SetDeadline(time.Time{}); err != nil {
		return fmt.Errorf("clear authentication deadline: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	skin, err := world.ParsePlayerSkin(c.pendingIdentity.SkinJSON)
	if err != nil {
		c.server.logger.Debug().Err(err).Msg("using the default player model")
	}
	c.pendingIdentity.SkinJSON = ""
	authenticatedPlayer := &player{
		skin:           skin,
		model:          c.server.defaultPlayerModel,
		clientConn:     c,
		PlayerIdentity: c.pendingIdentity,
	}
	c.pendingIdentity = playerauth.PlayerIdentity{}
	c.player = authenticatedPlayer
	return authenticatedPlayer.beginSetup()
}

func (c *clientConn) rejectAuthentication(reason string, err error) error {
	c.server.logger.Debug().Str("reason", reason).Err(err).Msg("player authentication rejected")
	return c.Disconnect(message.Translation("client.general.disconnect."+reason), DisconnectAuthFailed)
}
