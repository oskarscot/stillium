package auth

import (
	"context"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/rs/zerolog"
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
	if err := requestJSON(ctx, hytaleHTTPClient, http.MethodPost, endpoint, token, body, &reply); err != nil {
		return SessionResponse{}, fmt.Errorf("request game session: %w", err)
	}
	if reply.SessionToken == "" || reply.IdentityToken == "" || !reply.ExpiresAt.After(time.Now()) {
		return SessionResponse{}, fmt.Errorf("session response is missing usable credentials")
	}
	return reply, nil
}

func StartSessionKeepAlive(ctx context.Context, cfg *ServerSessionConfig, logger *zerolog.Logger) error {
	session := cfg.Snapshot()
	timer := time.NewTimer(sessionRefreshDelay(session.ExpiresAt))
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
		}
		if ctx.Err() != nil {
			return nil
		}

		logger.Info().Msg("refreshing server session")
		newSession, err := RefreshSession(ctx, session.SessionToken)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("refresh server session: %w", err)
		}

		cfg.mu.Lock()
		cfg.session = newSession
		cfg.mu.Unlock()
		session = newSession
		logger.Info().Msg("refreshed server session")
		timer.Reset(sessionRefreshDelay(session.ExpiresAt))
	}
}

func sessionRefreshDelay(expiresAt time.Time) time.Duration {
	remaining := time.Until(expiresAt)
	delay := remaining - 5*time.Minute
	if delay <= 0 {
		return remaining / 2
	}
	return delay
}
