package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"billevents/backend/internal/config"
	"billevents/backend/internal/httpapi"
)

func main() {
	// On a laptop, read settings from .env if the file exists.
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		fail(fmt.Errorf("read .env: %w", err))
	}

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		fail(err)
	}

	logger := newLogger(cfg)

	// No debug noise in production.
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	router, err := httpapi.NewRouter(logger)
	if err != nil {
		fail(fmt.Errorf("build router: %w", err))
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	logger.Info("server starting", "addr", cfg.Addr, "env", cfg.Env)

	if err := srv.ListenAndServe(); err != nil {
		fail(err)
	}
}

// newLogger: readable text on your laptop, JSON in production.
func newLogger(cfg config.Config) *slog.Logger {
	if cfg.IsProduction() {
		return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// fail prints the error and exits with code 1 ("something went wrong").
func fail(err error) {
	fmt.Fprintln(os.Stderr, "fatal:", err)
	os.Exit(1)
}