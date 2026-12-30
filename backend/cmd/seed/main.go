// Command seed fills the DEVELOPMENT database with the website's twelve sample events.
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

type sample struct {
	slug, title, category, venue, city string
	inDays, hour, minute               int // inDays < 0 means "next New Year's Eve"
	birr                               int64
	featured                           bool
	description                        string
}

const addisAbaba = "Addis Ababa"

// Same events, dates and prices as the website's data/events.js. The slug is also the image key.
var samples = []sample{
	{"addis-summer-festival", "Addis Summer Festival", "music", "Millennium Hall", addisAbaba, 9, 18, 0, 1500, true, "An open-air celebration of live music under the Addis sky. Bring your friends, dance with the crowd and enjoy a night built around Ethiopian and international sound."},
	{"addis-comedy-night", "Addis Comedy Night", "comedy", "Ghion Hotel", addisAbaba, 4, 19, 0, 800, true, "An evening of stand-up comedy in a relaxed, intimate setting. Come ready to laugh with a lineup of local comedians."},
	{"ethiopian-art-culture", "Ethiopian Art & Culture Exhibition", "exhibitions", "National Museum", addisAbaba, 16, 10, 0, 500, true, "Explore paintings, crafts and traditions from across Ethiopia in a day-long exhibition that celebrates the nation’s creative heritage."},
	{"simien-mountains", "Simien Mountains Hike", "outdoor", "Debark", "Simien Mountains", 12, 8, 0, 2000, true, "A guided hiking experience through the dramatic escarpments of the Simien Mountains. Expect sweeping views and fresh mountain air."},
	{"addis-jazz-night", "Addis Jazz Night", "music", "Fendika Cultural Center", addisAbaba, 6, 20, 0, 600, false, "A cozy evening of live jazz and Ethio-jazz in the heart of the city. Great music, great company."},
	{"food-festival", "Meskel Square Food Festival", "food_drink", "Meskel Square", addisAbaba, 2, 12, 0, 300, false, "Taste your way through traditional dishes and modern street food from local cooks and restaurants, all in one open-air space."},
	{"lake-tana", "Bahir Dar Lake Tana Boat Experience", "outdoor", "Lake Tana Shore", "Bahir Dar", 20, 7, 30, 1200, false, "Glide across Lake Tana and visit its island monasteries on a guided boat trip with time to explore and take photos."},
	{"coffee-festival", "Ethiopian Coffee Festival", "festivals", "Friendship Park", addisAbaba, 11, 10, 0, 250, false, "Celebrate the birthplace of coffee with tastings, traditional ceremonies and live demonstrations by local growers and roasters."},
	{"ethio-jazz", "Ethio-Jazz Revival Concert", "music", "Ethiopian National Theatre", addisAbaba, 23, 19, 30, 1000, false, "A concert honoring the golden era of Ethio-jazz, performed live in one of the capital’s most loved theatres."},
	{"magic-variety", "Addis Magic & Variety Show", "shows", "Ethiopian National Theatre", addisAbaba, 30, 18, 0, 700, false, "An entertaining night of magic, music and variety acts for the whole family."},
	{"gondar-castles", "Gondar Castles Heritage Tour", "arts_culture", "Fasil Ghebbi", "Gondar", 51, 9, 0, 900, false, "Walk through the royal enclosure of Gondar with a guide and learn the history behind the city’s famous castles."},
	{"new-years-eve", "New Year’s Eve Countdown Party", "festivals", "Millennium Hall", addisAbaba, -1, 21, 0, 1800, false, "Ring in the new year with music, lights and a midnight countdown alongside the city’s biggest crowd."},
}

// Earlier placeholder events that are no longer part of the sample set.
var retired = []string{"meskel-square-festival", "ethiopia-tech-summit", "hawassa-lakeside-run", "bahir-dar-art-fair", "adama-community-day"}

// r50 rounds to the nearest 50 birr using whole numbers only (no decimals with money).
func r50(n int64) int64 { return (n + 25) / 50 * 50 }

func startOf(e sample, now time.Time) time.Time {
	if e.inDays < 0 { // the next 31 December
		t := time.Date(now.Year(), time.December, 31, e.hour, e.minute, 0, 0, addis)
		if t.Before(now) {
			t = t.AddDate(1, 0, 0)
		}
		return t
	}
	d := now.AddDate(0, 0, e.inDays)
	return time.Date(d.Year(), d.Month(), d.Day(), e.hour, e.minute, 0, 0, addis)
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

	// One transaction: either everything below is saved, or nothing is.
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Tiers first, then events: the foreign key forbids deleting an event that still has tiers.
	if _, err := tx.Exec(ctx, `DELETE FROM ticket_tiers WHERE event_id IN (SELECT id FROM events WHERE slug = ANY($1))`, retired); err != nil {
		return fmt.Errorf("remove old tiers: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM events WHERE slug = ANY($1)`, retired); err != nil {
		return fmt.Errorf("remove old events: %w", err)
	}

	now := time.Now().In(addis)
	for _, e := range samples {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO events (slug, title, category, description, venue, city, starts_at, image_key, featured, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $1, $8, 'published')
			ON CONFLICT (slug) DO UPDATE SET
				title = EXCLUDED.title, category = EXCLUDED.category, description = EXCLUDED.description,
				venue = EXCLUDED.venue, city = EXCLUDED.city, starts_at = EXCLUDED.starts_at,
				featured = EXCLUDED.featured, status = 'published', updated_at = now()
			RETURNING id`,
			e.slug, e.title, e.category, e.description, e.venue, e.city, startOf(e, now), e.featured).Scan(&id)
		if err != nil {
			return fmt.Errorf("event %s: %w", e.slug, err)
		}

		tiers := []struct {
			code, name, note string
			birr             int64
		}{
			{"early", "Early Bird", "Limited-time price", e.birr},
			{"regular", "Regular", "General admission", r50(e.birr * 13 / 10)},
			{"vip", "VIP", "Priority entry and best views", r50(e.birr * 25 / 10)},
		}
		for i, t := range tiers {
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
