package auth

import (
	"encoding/json/v2"
	"fmt"
	"os"
)

type PersistedServerSession struct {
	RefreshToken string `json:"refresh_token"`
	Profile      string `json:"profile"`
}

const (
	SessionFile string = "server-auth.json"
)

func LoadPersistedLogin() (PersistedServerSession, error) {
	bytes, err := os.ReadFile(SessionFile)
	if err != nil {
		return PersistedServerSession{}, fmt.Errorf("could not open server session file: %w", err)
	}

	var session PersistedServerSession
	err = json.Unmarshal(bytes, &session)
	if err != nil {
		return PersistedServerSession{}, fmt.Errorf("unable to parse server session file: %w", err)
	}

	return session, nil
}

func SaveServerSession(s PersistedServerSession) error {
	bytes, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("coudl not encode session file: %w", err)
	}

	if err := os.WriteFile(SessionFile, bytes, 0o644); err != nil {
		return fmt.Errorf("unable to save session file: %w", err)
	}
	return nil
}
