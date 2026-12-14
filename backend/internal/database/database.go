// Package database opens and checks the connection pool to PostgreSQL.
package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect creates a connection pool and checks the database really answers.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// Don't include err: parse errors can echo the URL, which holds the password.
		return nil, errors.New("DATABASE_URL is not a valid connection string")
	}

	// Pool limits (the "taxi rank"). Tuned for real traffic in Stage 12.
	cfg.MaxConns = 10                      // never more than 10 open connections
	cfg.MaxConnIdleTime = 5 * time.Minute  // close taxis nobody used for 5 minutes
	cfg.MaxConnLifetime = time.Hour        // replace old connections now and then

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	// The pool connects lazily (only when first used), so we Ping to find
	// problems NOW, at startup, not on the first customer's request.
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database not reachable: %w", err)
	}

	return pool, nil
}