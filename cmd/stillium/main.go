package main

import (
	"os"
	"time"

	stillium "github.com/oskarscot/stillium/internal"
	"github.com/oskarscot/stillium/internal/config"
	"github.com/rs/zerolog"
)

func main() {
	logger := zerolog.New(zerolog.ConsoleWriter{
		Out:        os.Stdout,
		TimeFormat: time.RFC3339,
	}).With().Timestamp().Logger()

	cfg, err := config.LoadConfig()
	if err != nil {
		logger.Panic().Err(err).Msg("failed to load config")
	}

	logger.Info().Msg("config loaded!")

	var logLevel zerolog.Level
	switch cfg.App.LogLevel {
	case "trace":
		logLevel = zerolog.TraceLevel
	case "debug":
		logLevel = zerolog.DebugLevel
	case "info":
		logLevel = zerolog.InfoLevel
	case "warn":
		logLevel = zerolog.WarnLevel
	case "error":
		logLevel = zerolog.WarnLevel
	default:
		logLevel = zerolog.InfoLevel
	}

	zerolog.SetGlobalLevel(logLevel)
	logger.Debug().Str("level", logLevel.String()).Msg("log level set")

	s := stillium.NewApplication(&logger, cfg)

	if err := s.Run(); err != nil {
		logger.Fatal().Err(err).Msg("failed to run stillium")
	}
}
