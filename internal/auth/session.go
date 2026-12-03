package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"
)

const (
	HytaleNewSession     string = "https://sessions.hytale.com/game-session/new"
	HytaleRefreshSession string = "https://sessions.hytale.com/game-session/refresh"
	HytaleSessionJwks    string = "https://sessions.hytale.com/.well-known/jwks.json"
)

func NewSessionConfig(r SessionResponse) *ServerSessionConfig {
	return &ServerSessionConfig{
		ExpiresAt:     r.ExpiresAt,
		Audience:      uuid.New().String(),
		SessionToken:  r.SessionToken,
		IdentityToken: r.IdentityToken,
	}
}

func CreateNewSession(ctx context.Context, token, profile string) (SessionResponse, error) {
	body := &NewSessionRequest{
		UUID: profile,
	}

	bytes, err := json.Marshal(body)
	if err != nil {
		return SessionResponse{}, fmt.Errorf("could not encode session request: %w", err)
	}

	request, err := http.NewRequestWithContext(
		ctx,
		"POST",
		HytaleNewSession,
		strings.NewReader(string(bytes)),
	)

	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")

	response, err := hytaleHTTPClient.Do(request)
	if err != nil {
		return SessionResponse{}, fmt.Errorf("could not send new session request: %w", err)
	}
	defer response.Body.Close()

	var reply SessionResponse
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		return SessionResponse{}, fmt.Errorf("could not parse session response: %w", err)
	}

	return reply, nil
}

func RefreshSession(ctx context.Context, token string) (SessionResponse, error) {
	request, err := http.NewRequestWithContext(
		ctx,
		"POST",
		HytaleRefreshSession,
		nil,
	)

	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)

	response, err := hytaleHTTPClient.Do(request)
	if err != nil {
		return SessionResponse{}, fmt.Errorf("failed to send session refresh request: %w", err)
	}
	defer response.Body.Close()

	var reply SessionResponse
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		return SessionResponse{}, fmt.Errorf("could not decode session response: %w", err)
	}

	return reply, nil
}

func StartSessionKeepAlive(ctx context.Context, cfg *ServerSessionConfig) error {
	for {
		refreshAt := cfg.ExpiresAt.Add(-5 * time.Minute)

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Until(refreshAt)):
		}

		logger.Info().Msg("refreshing server session...")
		newSession, err := RefreshSession(ctx, cfg.SessionToken)
		if err != nil {
			return err
		}

		cfg.ExpiresAt = newSession.ExpiresAt
		cfg.IdentityToken = newSession.IdentityToken
		cfg.SessionToken = newSession.SessionToken
		logger.Info().Msg("successfully refreshed server session!")
	}
}
