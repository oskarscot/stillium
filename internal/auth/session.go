package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"uuid"
)

func NewSessionConfig(r NewSessionResponse) *ServerSessionConfig {
	return &ServerSessionConfig{
		Audience:      uuid.New().String(),
		SessionToken:  r.SessionToken,
		IdentityToken: r.IdentityToken,
	}
}

func CreateNewSession(ctx context.Context, token, profile string) (NewSessionResponse, error) {
	body := &NewSessionRequest{
		UUID: profile,
	}

	bytes, err := json.Marshal(body)
	if err != nil {
		return NewSessionResponse{}, fmt.Errorf("could not encode session request: %w", err)
	}

	request, err := http.NewRequestWithContext(
		ctx,
		"POST",
		HytaleNewSession,
		strings.NewReader(string(bytes)),
	)

	response, err := hytaleHTTPClient.Do(request)
	if err != nil {
		return NewSessionResponse{}, fmt.Errorf("could not send new session request: %w", err)
	}
	defer response.Body.Close()

	var reply NewSessionResponse
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		return NewSessionResponse{}, fmt.Errorf("could not parse session response: %w", err)
	}

	return reply, nil
}
