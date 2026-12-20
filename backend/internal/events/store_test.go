package events

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"billevents/backend/internal/database"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	_ = godotenv.Load("../../.env")
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("TEST_DATABASE_URL is not a valid connection string")
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatalf("refusing to run: database %q does not end in _test", cfg.ConnConfig.Database)
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `TRUNCATE ticket_tiers, events`); err != nil {
		t.Fatalf("empty tables (did you run the migrations on the test database?): %v", err)
	}
	return NewStore(pool)
}

func add(t *testing.T, s *Store, slug, category, city, status string, startsIn time.Duration) {
	t.Helper()
	if _, err := s.db.Exec(context.Background(), `
		INSERT INTO events (slug, title, category, venue, city, starts_at, status)
		VALUES ($1, $2, $3, 'Venue', $4, $5, $6)`,
		slug, "Title "+slug, category, city, time.Now().Add(startsIn), status); err != nil {
		t.Fatal(err)
	}
}

func slugs(t *testing.T, s *Store, f Filter) []string {
	t.Helper()
	rows, _, err := s.ListPublic(context.Background(), f, Cursor{}, 20)
	if err != nil {
		t.Fatalf("ListPublic: %v", err)
	}
	out := []string{}
	for _, r := range rows {
		out = append(out, r.Slug)
	}
	return out
}

func TestListPublicShowsOnlyUpcomingPublicEvents(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	day := 24 * time.Hour

	add(t, s, "jazz", "music", "Addis Ababa", "published", 2*day)
	add(t, s, "expo", "conferences", "Adama", "published", 1*day)
	add(t, s, "full", "music", "Adama", "sold_out", 3*day)
	add(t, s, "secret", "music", "Addis Ababa", "draft", 1*day)  // not public
	add(t, s, "old", "music", "Addis Ababa", "published", -2*day) // already over

	for _, price := range []int64{50000, 20000} {
		if _, err := s.db.Exec(ctx, `INSERT INTO ticket_tiers (event_id, code, name, price_santim)
			SELECT id, $1, 'Tier', $2 FROM events WHERE slug = 'jazz'`, "t"+time.Duration(price).String(), price); err != nil {
			t.Fatal(err)
		}
	}

	if got, want := slugs(t, s, Filter{}), []string{"expo", "jazz", "full"}; !slices.Equal(got, want) {
		t.Errorf("all = %v, want %v (soonest first, no draft, no past)", got, want)
	}
	if got, want := slugs(t, s, Filter{Category: "music"}), []string{"jazz", "full"}; !slices.Equal(got, want) {
		t.Errorf("music = %v, want %v", got, want)
	}
	if got, want := slugs(t, s, Filter{City: "Adama"}), []string{"expo", "full"}; !slices.Equal(got, want) {
		t.Errorf("Adama = %v, want %v", got, want)
	}
	if got, want := slugs(t, s, Filter{Search: "JAZ"}), []string{"jazz"}; !slices.Equal(got, want) {
		t.Errorf("search = %v, want %v (case must not matter)", got, want)
	}

	rows, _, _ := s.ListPublic(ctx, Filter{Search: "jazz"}, Cursor{}, 20)
	if len(rows) != 1 || rows[0].PriceFromSantim != 20000 {
		t.Errorf("lowest price = %+v, want 20000", rows)
	}
	if _, err := s.GetPublic(ctx, "secret"); err != ErrNotFound {
		t.Errorf("a draft must not be readable: err = %v", err)
	}
}

func TestListPublicPagesWithoutRepeats(t *testing.T) {
	s := testStore(t)
	for i, slug := range []string{"a", "b", "c", "d", "e"} {
		add(t, s, slug, "music", "Addis Ababa", "published", time.Duration(i+1)*time.Hour)
	}

	var all []string
	after := Cursor{}
	for page := 1; page <= 5; page++ {
		rows, next, err := s.ListPublic(context.Background(), Filter{}, after, 2)
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		for _, r := range rows {
			all = append(all, r.Slug)
		}
		if next == nil {
			break
		}
		after = *next
	}
	if want := []string{"a", "b", "c", "d", "e"}; !slices.Equal(all, want) {
		t.Errorf("pages gave %v, want %v", all, want)
	}
}