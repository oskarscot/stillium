package auth

import (
	"bytes"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	AuthGrantID        = 11
	AuthTokenID        = 12
	ServerAuthTokenID  = 13
	TokenPacketMinSize = 9
	AuthTokenMaxSize   = 49171

	maxTokenLength     = 8192
	maxGrantLength     = 4096
	maxChallengeLength = 64
)

type AuthGrant struct {
	AuthorizationGrant  *string
	ServerIdentityToken *string
}

func (*AuthGrant) ID() uint32 { return AuthGrantID }

func (p *AuthGrant) Serialize() ([]byte, error) {
	w := wire.NewWriter(TokenPacketMinSize)
	if err := w.OptionalString(1, 0, maxGrantLength, "AuthorizationGrant", p.AuthorizationGrant); err != nil {
		return nil, err
	}
	if err := w.OptionalString(5, 1, maxTokenLength, "ServerIdentityToken", p.ServerIdentityToken); err != nil {
		return nil, err
	}
	return w.Data, nil
}

func (*AuthGrant) Deserialize(payload []byte) (packet.Packet, error) {
	r, err := wire.NewReader(payload, TokenPacketMinSize)
	if err != nil {
		return nil, err
	}
	grant, err := r.OptionalString(1, 0, maxGrantLength, "AuthorizationGrant")
	if err != nil {
		return nil, err
	}
	identity, err := r.OptionalString(5, 1, maxTokenLength, "ServerIdentityToken")
	if err != nil {
		return nil, err
	}
	if err := r.Finish(); err != nil {
		return nil, err
	}
	return &AuthGrant{AuthorizationGrant: grant, ServerIdentityToken: identity}, nil
}

type AuthToken struct {
	AccessToken              *string
	ServerAuthorizationGrant *string
}

func (*AuthToken) ID() uint32 { return AuthTokenID }

func (p *AuthToken) Serialize() ([]byte, error) {
	w := wire.NewWriter(TokenPacketMinSize)
	if err := w.OptionalString(1, 0, maxTokenLength, "AccessToken", p.AccessToken); err != nil {
		return nil, err
	}
	if err := w.OptionalString(5, 1, maxGrantLength, "ServerAuthorizationGrant", p.ServerAuthorizationGrant); err != nil {
		return nil, err
	}
	return w.Data, nil
}

func (*AuthToken) Deserialize(payload []byte) (packet.Packet, error) {
	r, err := wire.NewReader(payload, TokenPacketMinSize)
	if err != nil {
		return nil, err
	}
	token, err := r.OptionalString(1, 0, maxTokenLength, "AccessToken")
	if err != nil {
		return nil, err
	}
	grant, err := r.OptionalString(5, 1, maxGrantLength, "ServerAuthorizationGrant")
	if err != nil {
		return nil, err
	}
	if err := r.Finish(); err != nil {
		return nil, err
	}
	return &AuthToken{AccessToken: token, ServerAuthorizationGrant: grant}, nil
}

type ServerAuthToken struct {
	ServerAccessToken *string
	PasswordChallenge []byte
}

func (*ServerAuthToken) ID() uint32 { return ServerAuthTokenID }

func (p *ServerAuthToken) Serialize() ([]byte, error) {
	w := wire.NewWriter(TokenPacketMinSize)
	if err := w.OptionalString(1, 0, maxTokenLength, "ServerAccessToken", p.ServerAccessToken); err != nil {
		return nil, err
	}
	w.Field(5, 1, p.PasswordChallenge != nil)
	if p.PasswordChallenge != nil {
		if err := w.Bytes(p.PasswordChallenge, maxChallengeLength, "PasswordChallenge"); err != nil {
			return nil, err
		}
	}
	return w.Data, nil
}

func (*ServerAuthToken) Deserialize(payload []byte) (packet.Packet, error) {
	r, err := wire.NewReader(payload, TokenPacketMinSize)
	if err != nil {
		return nil, err
	}
	token, err := r.OptionalString(1, 0, maxTokenLength, "ServerAccessToken")
	if err != nil {
		return nil, err
	}
	challenge, err := readOptionalBytes(r, 5, 1, maxChallengeLength, "PasswordChallenge")
	if err != nil {
		return nil, err
	}
	if err := r.Finish(); err != nil {
		return nil, err
	}
	return &ServerAuthToken{ServerAccessToken: token, PasswordChallenge: challenge}, nil
}

func readOptionalBytes(r *wire.Reader, slot, bit, max int, name string) ([]byte, error) {
	present, err := r.Field(slot, bit, name)
	if err != nil || !present {
		return nil, err
	}
	value, err := r.Bytes(max, name)
	if err != nil {
		return nil, err
	}
	return bytes.Clone(value), nil
}
