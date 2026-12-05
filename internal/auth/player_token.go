package auth

import (
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"
)

const tokenClockSkew = int64((5 * time.Minute) / time.Second)

type PlayerIdentity struct {
	UUID     string
	Username string
	SkinJSON string
}

type playerClaims struct {
	Issuer    string          `json:"iss"`
	Subject   string          `json:"sub"`
	Audience  json.RawMessage `json:"aud"`
	ExpiresAt *int64          `json:"exp"`
	NotBefore *int64          `json:"nbf"`
	IssuedAt  *int64          `json:"iat"`
	Scope     string          `json:"scope"`
	Username  string          `json:"username"`
	Profile   struct {
		Username string          `json:"username"`
		Skin     json.RawMessage `json:"skin"`
	} `json:"profile"`
	Confirmation struct {
		Fingerprint string `json:"x5t#S256"`
	} `json:"cnf"`
}

func (a *PlayerAuthenticator) ValidateIdentity(ctx context.Context, token, requiredScope string) (PlayerIdentity, error) {
	claims, err := a.verifyToken(ctx, token)
	if err != nil {
		return PlayerIdentity{}, err
	}
	if claims.Profile.Username == "" {
		return PlayerIdentity{}, fmt.Errorf("identity token is missing its profile username")
	}
	if !slices.Contains(strings.Fields(claims.Scope), requiredScope) {
		return PlayerIdentity{}, fmt.Errorf("identity token is missing required scope %s", requiredScope)
	}
	var skinJSON string
	_ = json.Unmarshal(claims.Profile.Skin, &skinJSON)
	return PlayerIdentity{UUID: claims.Subject, Username: claims.Profile.Username, SkinJSON: skinJSON}, nil
}

func (a *PlayerAuthenticator) ValidateAccessToken(ctx context.Context, token, audience, fingerprint string, identity PlayerIdentity) error {
	claims, err := a.verifyToken(ctx, token)
	if err != nil {
		return err
	}
	if !containsAudience(claims.Audience, audience) {
		return fmt.Errorf("access token was issued for a different server")
	}
	if fingerprint == "" || subtle.ConstantTimeCompare([]byte(claims.Confirmation.Fingerprint), []byte(fingerprint)) != 1 {
		return fmt.Errorf("access token does not match the QUIC peer certificate")
	}
	if claims.Subject != identity.UUID || claims.Username != identity.Username {
		return fmt.Errorf("access token does not match the Connect identity")
	}
	return nil
}

func (a *PlayerAuthenticator) verifyToken(ctx context.Context, token string) (playerClaims, error) {
	headerPart, rest, ok := strings.Cut(token, ".")
	payloadPart, signaturePart, hasSignature := strings.Cut(rest, ".")
	if !ok || !hasSignature {
		return playerClaims{}, fmt.Errorf("invalid JWT format")
	}

	headerJSON, err := base64.RawURLEncoding.DecodeString(headerPart)
	if err != nil {
		return playerClaims{}, fmt.Errorf("invalid JWT header encoding")
	}
	var header struct {
		Algorithm string   `json:"alg"`
		KeyID     string   `json:"kid"`
		Critical  []string `json:"crit"`
	}
	if err := json.Unmarshal(headerJSON, &header); err != nil || header.Algorithm != "EdDSA" || len(header.Critical) != 0 {
		return playerClaims{}, fmt.Errorf("invalid or unsupported JWT header")
	}

	signature, err := base64.RawURLEncoding.DecodeString(signaturePart)
	if err != nil || len(signature) != ed25519.SignatureSize {
		return playerClaims{}, fmt.Errorf("invalid Ed25519 signature encoding")
	}
	keys, err := a.signingKeys(ctx, false)
	if err != nil {
		return playerClaims{}, err
	}
	signed := []byte(headerPart + "." + payloadPart)
	if !verifyPlayerSignature(keys, header.KeyID, signed, signature) {
		keys, err = a.signingKeys(ctx, true)
		if err != nil {
			return playerClaims{}, err
		}
		if !verifyPlayerSignature(keys, header.KeyID, signed, signature) {
			return playerClaims{}, fmt.Errorf("JWT signature validation failed")
		}
	}

	payload, err := base64.RawURLEncoding.DecodeString(payloadPart)
	if err != nil {
		return playerClaims{}, fmt.Errorf("invalid JWT claims encoding")
	}
	var claims playerClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return playerClaims{}, fmt.Errorf("invalid JWT claims")
	}
	if claims.Issuer != hytaleSessionService {
		return playerClaims{}, fmt.Errorf("invalid JWT issuer")
	}
	if _, err := uuid.Parse(claims.Subject); err != nil {
		return playerClaims{}, fmt.Errorf("JWT subject is missing or is not a UUID")
	}
	now := time.Now().Unix()
	if claims.ExpiresAt == nil || *claims.ExpiresAt <= now-tokenClockSkew {
		return playerClaims{}, fmt.Errorf("JWT is missing expiration or has expired")
	}
	if (claims.NotBefore != nil && *claims.NotBefore > now+tokenClockSkew) ||
		(claims.IssuedAt != nil && *claims.IssuedAt > now+tokenClockSkew) {
		return playerClaims{}, fmt.Errorf("JWT is not yet valid")
	}
	return claims, nil
}

func verifyPlayerSignature(keys map[string]ed25519.PublicKey, kid string, signed, signature []byte) bool {
	if kid != "" {
		key, found := keys[kid]
		return found && ed25519.Verify(key, signed, signature)
	}
	for _, key := range keys {
		if ed25519.Verify(key, signed, signature) {
			return true
		}
	}
	return false
}

func containsAudience(claim json.RawMessage, expected string) bool {
	if expected == "" {
		return false
	}
	var one string
	if err := json.Unmarshal(claim, &one); err == nil {
		return one == expected
	}
	var many []string
	return json.Unmarshal(claim, &many) == nil && slices.Contains(many, expected)
}
