package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"billevents/backend/internal/config"
	"billevents/backend/internal/httpapi"
	"billevents/backend/internal/scan"
)

// setupScanner connects uploads to ClamAV. Optional on a laptop, required in production.
func setupScanner(cfg config.Config, logger *slog.Logger) (httpapi.Scanner, error) {
	addr := os.Getenv("CLAMAV_ADDR")
	if addr == "" {
		if cfg.IsProduction() {
			return nil, errors.New("CLAMAV_ADDR is required in production")
		}
		logger.Warn("CLAMAV_ADDR not set: uploads are NOT scanned for viruses")
		return nil, nil
	}
	clam := scan.New(addr)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := clam.Ping(ctx); err != nil {
		logger.Warn("ClamAV is not answering yet: uploads are refused until it does", "error", err)
	} else {
		logger.Info("virus scanning enabled", "addr", addr)
	}
	return clam, nil
}
