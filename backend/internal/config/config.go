// Package config reads the app's settings from environment variables.
package config

import (
	"fmt"
	"net"
)

// Config holds every setting the app needs.
// Later it will also hold the database URL and the Fayda settings.
type Config struct {
	Env  string // "development" or "production"
	Addr string // where the server listens, e.g. "localhost:8080"
}

// IsProduction is a method: a function attached to Config.
func (c Config) IsProduction() bool {
	return c.Env == "production"
}

// Load builds a Config. It receives getenv as a parameter instead of
// calling os.Getenv itself, so tests can pass in fake values.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Env:  valueOr(getenv("APP_ENV"), "development"),
		Addr: valueOr(getenv("HTTP_ADDR"), "localhost:8080"),
	}

	// Fail fast: a wrong setting stops the app at startup.
	if cfg.Env != "development" && cfg.Env != "production" {
		return Config{}, fmt.Errorf("APP_ENV must be \"development\" or \"production\", got %q", cfg.Env)
	}
	if _, _, err := net.SplitHostPort(cfg.Addr); err != nil {
		return Config{}, fmt.Errorf("HTTP_ADDR %q is not a valid host:port: %w", cfg.Addr, err)
	}

	return cfg, nil
}

// valueOr returns v, or fallback when v is empty.
func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}