// Command seed fills the DEVELOPMENT database with sample events.
// Safe to run again: it updates the same events instead of duplicating them.
//
//	go run ./cmd/seed
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"

	"billevents/backend/internal/config"
	"billevents/backend/internal/database"
)

// Ethiopia is UTC+3 all year (no daylight saving).
var addis = time.FixedZone("EAT", 3*60*60)

type tier struct {
	code, name string
	birr       int64
	note       string
}

type sample struct {
	slug, title, category, venue, city, description string
	inDays, hour                                    int
	featured                                        bool
	tiers                                           []tier
}

var standard = func(early, regular, vip int64) []tier {
	return []tier{
		{"early", "Early bird", early, "Limited number"},
		{"regular", "Regular", regular, "General admission"},
		{"vip", "VIP", vip, "Best view and fast entry"},
	}
}

var samples = []sample{
	{"addis-jazz-night", "Addis Jazz Night", "music", "Fendika Cultural Center", "Addis Ababa", "An evening of Ethio-jazz with live bands.", 6, 19, true, standard(250, 400, 900)},
	{"meskel-square-festival", "Meskel Square Festival", "festivals", "Meskel Square", "Addis Ababa", "Food, music and crafts in the heart of the city.", 12, 14, true, standard(150, 250, 600)},
	{"ethiopia-tech-summit", "Ethiopia Tech Summit", "conferences", "Skylight Hotel", "Addis Ababa", "Founders, engineers and investors in one room.", 20, 9, true, standard(800, 1200, 3000)},
	{"hawassa-lakeside-run", "Hawassa Lakeside Run", "sports", "Lake Hawassa Promenade", "Hawassa", "A 10 km community run along the lake.", 9, 7, false, standard(100, 150, 400)},
	{"bahir-dar-art-fair", "Bahir Dar Art Fair", "arts", "Blue Nile Gallery", "Bahir Dar", "Painters and sculptors from across Amhara.", 15, 10, false, standard(80, 120, 300)},
	{"adama-community-day", "Adama Community Day", "community", "Adama Stadium Grounds", "Adama", "A free family day with games and local food.", 4, 11, false, []tier{{"regular", "Free entry", 0, "Register to attend"}}},
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read .env: %w", err)
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	if cfg.IsProduction() {
		return errors.New("refusing to add sample data in production")
	}

	ctx := context.Background()
	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	// One transaction: either every sample event is saved, or none.
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	today := time.Now().In(addis)
	for _, e := range samples {
		day := today.AddDate(0, 0, e.inDays)
		startsAt := time.Date(day.Year(), day.Month(), day.Day(), e.hour, 0, 0, 0, addis)

		var id uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO events (slug, title, category, description, venue, city, starts_at, image_key, featured, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $1, $8, 'published')
			ON CONFLICT (slug) DO UPDATE SET
				title = EXCLUDED.title, category = EXCLUDED.category, description = EXCLUDED.description,
				venue = EXCLUDED.venue, city = EXCLUDED.city, starts_at = EXCLUDED.starts_at,
				featured = EXCLUDED.featured, status = 'published', updated_at = now()
			RETURNING id`,
			e.slug, e.title, e.category, e.description, e.venue, e.city, startsAt, e.featured).Scan(&id)
		if err != nil {
			return fmt.Errorf("event %s: %w", e.slug, err)
		}
		for i, t := range e.tiers {
			if _, err := tx.Exec(ctx, `
				INSERT INTO ticket_tiers (event_id, code, name, price_santim, note, sort_order)
				VALUES ($1, $2, $3, $4, $5, $6)
				ON CONFLICT (event_id, code) DO UPDATE SET
					name = EXCLUDED.name, price_santim = EXCLUDED.price_santim,
					note = EXCLUDED.note, sort_order = EXCLUDED.sort_order`,
				id, t.code, t.name, t.birr*100, t.note, i); err != nil {
				return fmt.Errorf("tier %s/%s: %w", e.slug, t.code, err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("seeded %d sample events\n", len(samples))
	return nil
}