package auth

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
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
	fetchDone    chan struct{}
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

	if err := requestJSON(ctx, a.client, http.MethodPost, hytaleJoinGrant, sessionToken, body, &reply); err != nil {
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

	if err := requestJSON(ctx, a.client, http.MethodPost, hytaleJoinToken, sessionToken, body, &reply); err != nil {
		return "", fmt.Errorf("exchange server grant: %w", err)
	}
	if reply.AccessToken == "" {
		return "", fmt.Errorf("session response is missing the server access token")
	}
	return reply.AccessToken, nil
}

func (a *PlayerAuthenticator) signingKeys(ctx context.Context, refresh bool) (map[string]ed25519.PublicKey, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		now := time.Now()
		a.mu.Lock()
		fresh := now.Before(a.keysExpireAt)
		coolingDown := now.Before(a.nextKeyFetch)
		if fresh && (!refresh || coolingDown) {
			keys := a.keys
			a.mu.Unlock()
			return keys, nil
		}
		if coolingDown {
			a.mu.Unlock()
			return nil, errors.New("Hytale signing keys are temporarily unavailable")
		}
		if done := a.fetchDone; done != nil {
			a.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-done:
				continue
			}
		}

		done := make(chan struct{})
		a.fetchDone = done
		a.mu.Unlock()

		keys, err := a.fetchSigningKeys(ctx)

		a.mu.Lock()
		if err == nil {
			a.keys = keys
			a.keysExpireAt = time.Now().Add(signingKeyTTL)
		}
		if err == nil || ctx.Err() == nil {
			a.nextKeyFetch = time.Now().Add(signingKeyRetryInterval)
		}
		a.fetchDone = nil
		close(done)
		a.mu.Unlock()
		return keys, err
	}
}

func (a *PlayerAuthenticator) fetchSigningKeys(ctx context.Context) (map[string]ed25519.PublicKey, error) {
	var reply SessionJwksResponse
	if err := requestJSON(ctx, a.client, http.MethodGet, HytaleSessionJwks, "", nil, &reply); err != nil {
		return nil, fmt.Errorf("fetch Hytale signing keys: %w", err)
	}

	keys := make(map[string]ed25519.PublicKey)
	for _, key := range reply.Keys {
		validType := key.Kty == "OKP" && key.Crv == "Ed25519"
		validPurpose := (key.Alg == "" || key.Alg == "EdDSA") && (key.Use == "" || key.Use == "sig")
		if key.Kid == "" || !validType || !validPurpose {
			continue
		}
		publicKey, err := base64.RawURLEncoding.DecodeString(key.X)
		if err != nil || len(publicKey) != ed25519.PublicKeySize {
			continue
		}
		if _, exists := keys[key.Kid]; exists {
			return nil, errors.New("duplicate signing key ID in Hytale key set")
		}
		keys[key.Kid] = ed25519.PublicKey(publicKey)
	}
	if len(keys) == 0 {
		return nil, errors.New("Hytale key set contains no usable signing keys")
	}

	return keys, nil
}
