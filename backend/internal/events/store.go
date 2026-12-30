// Package events reads the events customers can see.
package events

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"billevents/backend/internal/events/gen"
)

var ErrNotFound = errors.New("event not found")

// An event stays visible for 6 hours after it starts (same rule as the website).
const grace = 6 * time.Hour

type Store struct {
	q   *gen.Queries
	db  *pgxpool.Pool
	now func() time.Time // tests can swap the clock
}

func NewStore(db *pgxpool.Pool) *Store {
	return &Store{q: gen.New(db), db: db, now: time.Now}
}

// Filter narrows the list. Empty fields mean "any".
type Filter struct {
	Category     string
	City         string
	Search       string
	FeaturedOnly bool
}

// Cursor is the bookmark: "continue after this event".
type Cursor struct {
	After time.Time
	ID    uuid.UUID
}

// Detail is one event as the PUBLIC sees it: tiers without quantities.
type Detail struct {
	Event  gen.Event
	Tiers  []gen.ListTicketTiersRow
	Images []gen.ListEventImagesRow
}

// ListPublic returns one page of upcoming public events, soonest first,
// plus the bookmark for the next page (nil on the last page).
func (s *Store) ListPublic(ctx context.Context, f Filter, after Cursor, limit int) ([]gen.ListPublicEventsRow, *Cursor, error) {
	if limit < 1 || limit > 50 {
		limit = 12
	}
	var featured *bool
	if f.FeaturedOnly {
		yes := true
		featured = &yes
	}
	rows, err := s.q.ListPublicEvents(ctx, gen.ListPublicEventsParams{
		FromTime:  s.now().Add(-grace),
		AfterTime: after.After,
		AfterID:   after.ID,
		Category:  optional(f.Category),
		City:      optional(f.City),
		Featured:  featured,
		Search:    optional(f.Search),
		MaxRows:   int32(limit + 1), // one extra row tells us whether a next page exists
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list events: %w", err)
	}
	var next *Cursor
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = &Cursor{After: last.StartsAt, ID: last.ID}
	}
	return rows, next, nil
}

// GetPublic finds one public event by its slug, or returns ErrNotFound.
func (s *Store) GetPublic(ctx context.Context, slug string) (Detail, error) {
	ev, err := s.q.GetPublicEventBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("get event: %w", err)
	}
	tiers, err := s.q.ListTicketTiers(ctx, ev.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("get event tiers: %w", err)
	}
	images, err := s.q.ListEventImages(ctx, ev.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("get event images: %w", err)
	}
	return Detail{Event: ev, Tiers: tiers, Images: images}, nil
}

// optional turns "" into nil (NULL = "no filter").
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
