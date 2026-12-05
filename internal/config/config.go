package config

import (
	"errors"
	"os"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/rs/zerolog"
	"go.yaml.in/yaml/v4"
)

const (
	ConfigFile string = "config.yaml"
)

var (
	logger zerolog.Logger = zerolog.New(zerolog.ConsoleWriter{
		Out:        os.Stdout,
		TimeFormat: time.RFC3339,
	}).With().Timestamp().Logger()
)

type Config struct {
	App    AppConfig    `yaml:"app" validate:"required"`
	Server ServerConfig `yaml:"server" validate:"required"`
}

type ServerConfig struct {
	Port  string      `yaml:"port" validate:"required"`
	World WorldConfig `yaml:"world"`
}

const DefaultWorldPrefab = "world"

type WorldConfig struct {
	Prefab string        `yaml:"prefab"`
	Spawn  SpawnPosition `yaml:"spawn"`
}

type SpawnPosition struct {
	X float64 `yaml:"x"`
	Y float64 `yaml:"y"`
	Z float64 `yaml:"z"`
}

func defaultWorldConfig() WorldConfig {
	return WorldConfig{
		Prefab: DefaultWorldPrefab,
		Spawn:  SpawnPosition{X: 16.5, Y: 1.01, Z: 16.5},
	}
}

type AppConfig struct {
	LogLevel string `yaml:"log-level" validate:"required"`
}

func LoadConfig() (*Config, error) {
	config := &Config{Server: ServerConfig{World: defaultWorldConfig()}}

	bytes, err := os.ReadFile(ConfigFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			logger.Warn().Msg("config does not exist, creating default...")
			config := createDefaultConfig()
			bytes, err = yaml.Marshal(config)
			if err != nil {
				logger.Error().Err(err).Msg("unable to create config file")
				return &Config{}, nil
			}
			if err := os.WriteFile(ConfigFile, bytes, 0o644); err != nil {
				logger.Error().Err(err).Msg("could not write config file")
			}
			logger.Info().Msg("created default config file!")
			return config, nil
		}
		logger.Fatal().Err(err).Msg("unable to read config file")
		return &Config{}, nil
	}

	if err := yaml.Load(bytes, config, yaml.WithKnownFields()); err != nil {
		logger.Fatal().Err(err).Msg("unable to load config")
	}

	validate := validator.New()
	if err := validate.Struct(config); err != nil {
		logger.Fatal().Err(err).Msg("could not validate the config")
	}

	return config, nil
}

func createDefaultConfig() *Config {
	config := &Config{
		App: AppConfig{
			LogLevel: "trace",
		},
		Server: ServerConfig{
			Port:  "5555",
			World: defaultWorldConfig(),
		},
	}
	return config
}
