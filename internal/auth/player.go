package auth

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const (
	hytaleJoinGrant = hytaleSessionService + "/server-join/auth-grant"
	hytaleJoinToken = hytaleSessionService + "/server-join/auth-token"

	signingKeyTTL           = time.Hour
	signingKeyRetryInterval = 30 * time.Second

	PlayerScope = "hytale:client"
	EditorScope = "hytale:editor"
)

// the player authenticator shares the Session Service client and signing keys across connections
type PlayerAuthenticator struct {
	client *http.Client

	mu           sync.Mutex
	keys         map[string]ed25519.PublicKey
	keysExpireAt time.Time
	nextKeyFetch time.Time
}

func NewPlayerAuthenticator() *PlayerAuthenticator {
	return &PlayerAuthenticator{client: hytaleHTTPClient}
}

func (a *PlayerAuthenticator) RequestGrant(ctx context.Context, identityToken, audience, sessionToken string) (string, error) {
	body := struct {
		IdentityToken string `json:"identityToken"`
		Audience      string `json:"aud"`
	}{IdentityToken: identityToken, Audience: audience}
	var reply struct {
		AuthorizationGrant string `json:"authorizationGrant"`
	}

	if err := sessionRequest(ctx, a.client, http.MethodPost, hytaleJoinGrant, sessionToken, body, &reply); err != nil {
		return "", fmt.Errorf("request player grant: %w", err)
	}
	if reply.AuthorizationGrant == "" {
		return "", fmt.Errorf("session response is missing the player grant")
	}
	return reply.AuthorizationGrant, nil
}

func (a *PlayerAuthenticator) ExchangeGrant(ctx context.Context, grant, fingerprint, sessionToken string) (string, error) {
	body := struct {
		AuthorizationGrant string `json:"authorizationGrant"`
		Fingerprint        string `json:"x509Fingerprint"`
	}{AuthorizationGrant: grant, Fingerprint: fingerprint}
	var reply struct {
		AccessToken string `json:"accessToken"`
	}

	if err := sessionRequest(ctx, a.client, http.MethodPost, hytaleJoinToken, sessionToken, body, &reply); err != nil {
		return "", fmt.Errorf("exchange server grant: %w", err)
	}
	if reply.AccessToken == "" {
		return "", fmt.Errorf("session response is missing the server access token")
	}
	return reply.AccessToken, nil
}

func (a *PlayerAuthenticator) signingKeys(ctx context.Context, refresh bool) (map[string]ed25519.PublicKey, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	now := time.Now()
	fresh := now.Before(a.keysExpireAt)
	if fresh && !refresh {
		return a.keys, nil
	}

	if now.Before(a.nextKeyFetch) {
		if fresh {
			return a.keys, nil
		}
		return nil, fmt.Errorf("Hytale signing keys are temporarily unavailable")
	}

	var reply SessionJwksResponse
	if err := sessionRequest(ctx, a.client, http.MethodGet, HytaleSessionJwks, "", nil, &reply); err != nil {
		if ctx.Err() == nil {
			a.nextKeyFetch = time.Now().Add(signingKeyRetryInterval)
		}
		return nil, fmt.Errorf("fetch Hytale signing keys: %w", err)
	}
	a.nextKeyFetch = time.Now().Add(signingKeyRetryInterval)

	keys := make(map[string]ed25519.PublicKey)
	for _, key := range reply.Keys {
		if key.Kid == "" || key.Kty != "OKP" || key.Crv != "Ed25519" ||
			(key.Alg != "" && key.Alg != "EdDSA") || (key.Use != "" && key.Use != "sig") {
			continue
		}
		publicKey, err := base64.RawURLEncoding.DecodeString(key.X)
		if err == nil && len(publicKey) == ed25519.PublicKeySize {
			if _, exists := keys[key.Kid]; exists {
				return nil, fmt.Errorf("duplicate signing key ID in Hytale key set")
			}
			keys[key.Kid] = ed25519.PublicKey(publicKey)
		}
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("Hytale key set contains no usable signing keys")
	}

	a.keys = keys
	a.keysExpireAt = time.Now().Add(signingKeyTTL)
	return keys, nil
}
