package stillium

import (
	"context"
	"os"
	"os/signal"
	"syscall"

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
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	fatalErr := make(chan error, 1)

	cfg, err := auth.AuthenticateServer(ctx)
	if err != nil {
		return err
	}
	s.serverSession = cfg

	go func() {
		if err := auth.StartSessionKeepAlive(ctx, cfg); err != nil && ctx.Err() == nil {
			fatalErr <- err
		}
	}()

	s.logger.Info().Msg("server authenticated")

	select {
	case err := <-fatalErr:
		return err
	case <-ctx.Done():
		return nil
	}
}
