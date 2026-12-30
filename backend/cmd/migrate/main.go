// Command migrate applies or undoes database migrations.
//
//	go run ./cmd/migrate up       apply all new migrations
//	go run ./cmd/migrate down     undo the LAST migration (blocked in production)
//	go run ./cmd/migrate status   show which migrations are applied
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver for database/sql
	"github.com/joho/godotenv"
	"github.com/pressly/goose/v3"

	"billevents/backend/internal/config"
	"billevents/backend/migrations"
)

// Only safe commands. goose also has "reset" (undo EVERYTHING); we don't offer it.
var allowed = map[string]bool{"up": true, "down": true, "status": true, "version": true}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || !allowed[args[0]] {
		return errors.New("usage: go run ./cmd/migrate <up|down|status|version>")
	}
	command := args[0]

	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read .env: %w", err)
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	// "down" deletes tables and their data. Never on the real server by accident.
	if command == "down" && cfg.IsProduction() {
		return errors.New("refusing to run \"down\" in production")
	}

	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		return errors.New("DATABASE_URL is not a valid connection string")
	}
	defer db.Close()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}

	return goose.RunContext(context.Background(), command, db, ".")
}
