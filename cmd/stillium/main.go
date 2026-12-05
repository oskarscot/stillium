package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	stillium "github.com/oskarscot/stillium/internal"
	"github.com/oskarscot/stillium/internal/config"
	"github.com/rs/zerolog"
)

func main() {
	logger := zerolog.New(zerolog.ConsoleWriter{
		Out:        os.Stderr,
		TimeFormat: time.RFC3339,
	}).With().Timestamp().Logger()

	if err := run(logger); err != nil {
		logger.Error().Err(err).Msg("stillium stopped")
		os.Exit(1)
	}
}

func run(logger zerolog.Logger) error {
	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}

	level, err := zerolog.ParseLevel(cfg.App.LogLevel)
	if err != nil {
		level = zerolog.InfoLevel
	}
	logger = logger.Level(level)
	logger.Info().Msg("config loaded")
	logger.Debug().Str("level", level.String()).Msg("log level set")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return stillium.NewApplication(&logger, cfg).Run(ctx)
}
