package stillium

import (
	"context"
	"errors"

	"github.com/oskarscot/stillium/internal/auth"
	"github.com/oskarscot/stillium/internal/config"
	"github.com/oskarscot/stillium/internal/server"
	"github.com/rs/zerolog"
)

type Stillium struct {
	logger *zerolog.Logger
	config *config.Config
}

func NewApplication(logger *zerolog.Logger, cfg *config.Config) *Stillium {
	return &Stillium{logger: logger, config: cfg}
}

func (s *Stillium) Run(ctx context.Context) error {
	session, err := auth.AuthenticateServer(ctx, s.logger)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	sessionDone := make(chan error, 1)
	go func() {
		err := auth.StartSessionKeepAlive(ctx, session, s.logger)
		sessionDone <- err
		if err != nil {
			cancel()
		}
	}()

	s.logger.Info().Msg("server authenticated")
	srv := server.NewServer(&s.config.Server, session, s.logger)
	serveErr := srv.ListenAndServe(ctx)
	cancel()
	return errors.Join(serveErr, <-sessionDone)
}
