package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/go-playground/validator/v10"
	"go.yaml.in/yaml/v4"
)

const ConfigFile = "config.yaml"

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
	data, err := os.ReadFile(ConfigFile)
	if errors.Is(err, os.ErrNotExist) {
		return writeDefaultConfig()
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ConfigFile, err)
	}

	cfg := &Config{Server: ServerConfig{World: defaultWorldConfig()}}
	if err := yaml.Load(data, cfg, yaml.WithKnownFields()); err != nil {
		return nil, fmt.Errorf("parse %s: %w", ConfigFile, err)
	}
	if err := validator.New().Struct(cfg); err != nil {
		return nil, fmt.Errorf("validate %s: %w", ConfigFile, err)
	}
	return cfg, nil
}

func writeDefaultConfig() (*Config, error) {
	cfg := &Config{
		App: AppConfig{LogLevel: "trace"},
		Server: ServerConfig{
			Port:  "5555",
			World: defaultWorldConfig(),
		},
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("encode default config: %w", err)
	}
	if err := os.WriteFile(ConfigFile, data, 0o644); err != nil {
		return nil, fmt.Errorf("write %s: %w", ConfigFile, err)
	}
	return cfg, nil
}
