// Package config reads the service's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
)

// Config holds every setting the service takes from its environment.
type Config struct {
	DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
	Port        uint16 `env:"PORT" envDefault:"8080"`

	// RequestTimeout stops a stalled database from holding requests, and the
	// connections they use, indefinitely.
	RequestTimeout time.Duration `env:"REQUEST_TIMEOUT" envDefault:"10s"`

	// Debug turns on features for development, such as the REST API docs, the
	// GraphQL playground and reading the GraphQL schema. Leave it off in production.
	Debug bool `env:"DEBUG" envDefault:"false"`
}

// Load reads the configuration and reports every missing or invalid value.
func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, fmt.Errorf("loading configuration: %w", err)
	}
	if cfg.RequestTimeout <= 0 {
		return Config{}, errors.New("loading configuration: REQUEST_TIMEOUT must be more than 0")
	}
	return cfg, nil
}
