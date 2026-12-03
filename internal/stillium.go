package stillium

import (
	"context"

	"github.com/oskarscot/stillium/internal/auth"
	"github.com/rs/zerolog"
)

type Stillium struct {
	logger *zerolog.Logger
}

func NewApplication(logger *zerolog.Logger) *Stillium {
	return &Stillium{
		logger: logger,
	}
}

func (s *Stillium) Run() error {
	ctx := context.Background()

	if err := auth.AuthenticateServer(ctx); err != nil {
		s.logger.Fatal().Err(err).Msg("unable to authenticate stillium against hytale")
	}

	return nil
}
