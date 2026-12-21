// Package config reads the app's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// Config holds every setting the app needs.
type Config struct {
	Env         string   // "development" or "production"
	Addr        string   // where the server listens, e.g. "localhost:8080"
	DatabaseURL string   // SECRET: contains the password. Never log or print it.
	CORSOrigins []string // websites allowed to call the API from a browser
	StaffKey    string   // SECRET: back office key. Empty = staff routes off.
	UploadDir   string   // folder for uploaded files (development storage)
}

// Used only in development when CORS_ORIGINS is not set: the two Vite apps.
const devCORSOrigins = "http://localhost:5173,http://localhost:5174,http://localhost:5175"

func (c Config) IsProduction() bool {
	return c.Env == "production"
}

// Load builds a Config from getenv (os.Getenv in the real app, a fake in tests).
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Env:         valueOr(getenv("APP_ENV"), "development"),
		Addr:        valueOr(getenv("HTTP_ADDR"), "localhost:8080"),
		DatabaseURL: getenv("DATABASE_URL"),
		UploadDir:   valueOr(getenv("UPLOAD_DIR"), "data/uploads"),
	}

	if cfg.Env != "development" && cfg.Env != "production" {
		return Config{}, fmt.Errorf("APP_ENV must be \"development\" or \"production\", got %q", cfg.Env)
	}
	if _, _, err := net.SplitHostPort(cfg.Addr); err != nil {
		return Config{}, fmt.Errorf("HTTP_ADDR %q is not a valid host:port: %w", cfg.Addr, err)
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required (see .env.example)")
	}

	origins := getenv("CORS_ORIGINS")
	if origins == "" {
		// In production a forgotten guest list must stop the app, not silently allow localhost.
		if cfg.IsProduction() {
			return Config{}, errors.New("CORS_ORIGINS is required in production (e.g. https://organizer.billevents.et)")
		}
		origins = devCORSOrigins
	}
	list, err := parseOrigins(origins)
	if err != nil {
		return Config{}, err
	}
		cfg.CORSOrigins = list

	cfg.StaffKey = getenv("STAFF_API_KEY")
	if cfg.StaffKey != "" && len(cfg.StaffKey) < 32 {
		// A short key can be guessed. Name the setting, never its value.
		return Config{}, errors.New("STAFF_API_KEY must be at least 32 characters (or empty to switch staff routes off)")
	}

	return cfg, nil
}

// parseOrigins splits "a,b" and checks each looks like https://host[:port] (no path, no *).
func parseOrigins(s string) ([]string, error) {
	var out []string
	for _, o := range strings.Split(s, ",") {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
			return nil, fmt.Errorf("CORS_ORIGINS: %q must look like https://example.com (no path, no trailing slash, no *)", o)
		}
		out = append(out, o)
	}
	if len(out) == 0 {
		return nil, errors.New("CORS_ORIGINS has no origins")
	}
	return out, nil
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}