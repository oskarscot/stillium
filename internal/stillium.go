package stillium

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/oskarscot/stillium/internal/auth"
	"github.com/oskarscot/stillium/internal/config"
	"github.com/oskarscot/stillium/internal/server"
	"github.com/rs/zerolog"
)

type Stillium struct {
	Logger        *zerolog.Logger
	Config        *config.Config
	ServerSession *auth.ServerSessionConfig
}

func NewApplication(logger *zerolog.Logger, cfg *config.Config) *Stillium {
	return &Stillium{
		Logger: logger,
		Config: cfg,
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
	s.ServerSession = cfg

	go func() {
		if err := auth.StartSessionKeepAlive(ctx, cfg); err != nil && ctx.Err() == nil {
			fatalErr <- err
		}
	}()

	server := server.NewServer(&s.Config.Server, cfg)

	go func() {
		if err := server.ListenAndServe(ctx); err != nil && ctx.Err() == nil {
			fatalErr <- err
		}
	}()

	s.Logger.Info().Msg("server authenticated")

	select {
	case err := <-fatalErr:
		return err
	case <-ctx.Done():
		return nil
	}
}
