package auth

import (
	"context"
	"fmt"
	"net/http"
	"time"
	"uuid"
)

const (
	hytaleSessionService = "https://sessions.hytale.com"
	HytaleNewSession     = hytaleSessionService + "/game-session/new"
	HytaleRefreshSession = hytaleSessionService + "/game-session/refresh"
	HytaleSessionJwks    = hytaleSessionService + "/.well-known/jwks.json"
)

func NewSessionConfig(r SessionResponse) *ServerSessionConfig {
	return &ServerSessionConfig{
		audience: uuid.New().String(),
		session:  r,
	}
}

func (cfg *ServerSessionConfig) Audience() string {
	return cfg.audience
}

func (cfg *ServerSessionConfig) Snapshot() SessionResponse {
	cfg.mu.RLock()
	defer cfg.mu.RUnlock()
	return cfg.session
}

func CreateNewSession(ctx context.Context, token, profile string) (SessionResponse, error) {
	return requestSession(ctx, HytaleNewSession, token, NewSessionRequest{UUID: profile})
}

func RefreshSession(ctx context.Context, token string) (SessionResponse, error) {
	return requestSession(ctx, HytaleRefreshSession, token, nil)
}

func requestSession(ctx context.Context, endpoint, token string, body any) (SessionResponse, error) {
	var reply SessionResponse
	if err := sessionRequest(ctx, hytaleHTTPClient, http.MethodPost, endpoint, token, body, &reply); err != nil {
		return SessionResponse{}, fmt.Errorf("request game session: %w", err)
	}
	if reply.SessionToken == "" || reply.IdentityToken == "" || !reply.ExpiresAt.After(time.Now()) {
		return SessionResponse{}, fmt.Errorf("session response is missing usable credentials")
	}
	return reply, nil
}

func StartSessionKeepAlive(ctx context.Context, cfg *ServerSessionConfig) error {
	for {
		session := cfg.Snapshot()
		refreshAt := session.ExpiresAt.Add(-5 * time.Minute)

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Until(refreshAt)):
		}

		logger.Info().Msg("refreshing server session...")
		newSession, err := RefreshSession(ctx, session.SessionToken)
		if err != nil {
			return err
		}

		cfg.mu.Lock()
		cfg.session = newSession
		cfg.mu.Unlock()
		logger.Info().Msg("successfully refreshed server session!")
	}
}
