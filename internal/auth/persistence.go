package auth

import (
	"encoding/json/v2"
	"errors"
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
	data, err := os.ReadFile(SessionFile)
	if err != nil {
		return PersistedServerSession{}, fmt.Errorf("could not open server session file: %w", err)
	}

	var session PersistedServerSession
	if err := json.Unmarshal(data, &session); err != nil {
		return PersistedServerSession{}, fmt.Errorf("unable to parse server session file: %w", err)
	}

	if session.RefreshToken == "" || session.Profile == "" {
		return PersistedServerSession{}, errors.New("server session file is missing the refresh token or profile")
	}
	return session, nil
}

func SaveServerSession(session PersistedServerSession) error {
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("encode server session file: %w", err)
	}

	// write rotated credentials privately before replacing the previous session
	file, err := os.CreateTemp(".", ".server-auth-*")
	if err != nil {
		return fmt.Errorf("create temporary server session file: %w", err)
	}
	defer os.Remove(file.Name())

	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return fmt.Errorf("write server session file: %w", err)
	}
	if err := os.Rename(file.Name(), SessionFile); err != nil {
		return fmt.Errorf("replace server session file: %w", err)
	}
	return nil
}
