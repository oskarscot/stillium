package stillium

import (
	"context"

	"github.com/oskarscot/stillium/internal/auth"
	"github.com/rs/zerolog"
)

type Stillium struct {
	logger        *zerolog.Logger
	serverSession *auth.ServerSessionConfig
}

func NewApplication(logger *zerolog.Logger) *Stillium {
	return &Stillium{
		logger: logger,
	}
}

func (s *Stillium) Run() error {
	ctx := context.Background()

	cfg, err := auth.AuthenticateServer(ctx)
	if err != nil {
		return err
	}
	s.serverSession = cfg

	return nil
}
