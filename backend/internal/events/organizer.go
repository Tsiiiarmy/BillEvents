package events

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"billevents/backend/internal/events/gen"
)

// Categories an organizer may choose. They match the public website's list.
var Categories = map[string]bool{
	"music": true, "festivals": true, "shows": true, "exhibitions": true,
	"outdoor": true, "comedy": true, "arts_culture": true, "food_drink": true,
}

// OrganizerActions is the organizer's (much smaller) state machine.
var OrganizerActions = map[string]Rule{
	"submit":  {From: []string{"draft", "changes_required"}, To: "pending_review"},
	"publish": {From: []string{"approved"}, To: "published"},
}

// Draft is what an organizer fills in. No status, slug or owner: the server decides those.
type Draft struct {
	Title, Category, Description, Venue, City string
	StartsAt                                  time.Time
	Tiers                                     []DraftTier
}

type DraftTier struct {
	Code, Name, Note string
	PriceSantim      int64
}

const (
	slugAlphabet    = "23456789abcdefghjklmnpqrstuvwxyz" // 32 characters: every one equally likely
	maxSlugAttempts = 3
)

// newSlug turns "Addis Jazz Night!" into "addis-jazz-night-7kq2".
// The random tail keeps two events with the same title apart.
func newSlug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	base := strings.Trim(b.String(), "-")
	if len(base) > 60 {
		base = strings.Trim(base[:60], "-")
	}
	if base == "" {
		base = "event" // a title written entirely in Amharic, for example
	}
	tail := make([]byte, 4)
	if _, err := rand.Read(tail); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	for i := range tail {
		tail[i] = slugAlphabet[int(tail[i])%len(slugAlphabet)]
	}
	return base + "-" + string(tail)
}

// CreateDraft saves a new event as a draft owned by this organizer.
func (s *Store) CreateDraft(ctx context.Context, owner uuid.UUID, d Draft) (gen.Event, error) {
	for attempt := 0; attempt < maxSlugAttempts; attempt++ {
		ev, err := s.createDraft(ctx, owner, d, newSlug(d.Title))
		if isUniqueViolation(err, "events_slug_key") {
			continue // that address is taken (very rare): try another
		}
		return ev, err
	}
	return gen.Event{}, errors.New("create event: could not make a unique address")
}

// The event, its owner and its tickets are saved together, or not at all.
func (s *Store) createDraft(ctx context.Context, owner uuid.UUID, d Draft, slug string) (gen.Event, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return gen.Event{}, fmt.Errorf("create event: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	ev, err := q.CreateEvent(ctx, gen.CreateEventParams{
		Slug: slug, Title: d.Title, Category: d.Category, Description: d.Description,
		Venue: d.Venue, City: d.City, StartsAt: d.StartsAt,
	})
	if err != nil {
		return gen.Event{}, fmt.Errorf("create event: %w", err)
	}
	if err := q.SetEventOwner(ctx, gen.SetEventOwnerParams{EventID: ev.ID, ApplicationID: owner}); err != nil {
		return gen.Event{}, fmt.Errorf("create event: owner: %w", err)
	}
	if err := insertTiers(ctx, q, ev.ID, d.Tiers); err != nil {
		return gen.Event{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return gen.Event{}, fmt.Errorf("create event: commit: %w", err)
	}
	return ev, nil
}

// UpdateDraft changes an event's details. Only while it is a draft or has changes requested:
// what staff approved must not change behind their back.
func (s *Store) UpdateDraft(ctx context.Context, owner uuid.UUID, slug string, d Draft) (gen.Event, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return gen.Event{}, fmt.Errorf("update event: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	ev, err := q.GetOwnedEventForUpdate(ctx, gen.GetOwnedEventForUpdateParams{Slug: slug, ApplicationID: owner})
	if errors.Is(err, pgx.ErrNoRows) {
		return gen.Event{}, ErrNotFound
	}
	if err != nil {
		return gen.Event{}, fmt.Errorf("update event: lock: %w", err)
	}
	if ev.Status != "draft" && ev.Status != "changes_required" {
		return gen.Event{}, ErrNotAllowed
	}

	updated, err := q.UpdateEventDetails(ctx, gen.UpdateEventDetailsParams{
		ID: ev.ID, Title: d.Title, Category: d.Category, Description: d.Description,
		Venue: d.Venue, City: d.City, StartsAt: d.StartsAt,
	})
	if err != nil {
		return gen.Event{}, fmt.Errorf("update event: %w", err)
	}
	if err := q.DeleteTicketTiers(ctx, ev.ID); err != nil {
		return gen.Event{}, fmt.Errorf("update event: clear tiers: %w", err)
	}
	if err := insertTiers(ctx, q, ev.ID, d.Tiers); err != nil {
		return gen.Event{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return gen.Event{}, fmt.Errorf("update event: commit: %w", err)
	}
	return updated, nil
}

func insertTiers(ctx context.Context, q *gen.Queries, eventID uuid.UUID, tiers []DraftTier) error {
	for i, t := range tiers {
		if err := q.InsertTicketTier(ctx, gen.InsertTicketTierParams{
			EventID: eventID, Code: t.Code, Name: t.Name, PriceSantim: t.PriceSantim, Note: t.Note, SortOrder: int32(i),
		}); err != nil {
			return fmt.Errorf("save ticket tier %q: %w", t.Code, err)
		}
	}
	return nil
}

// ListOwned returns this organizer's events, newest first.
func (s *Store) ListOwned(ctx context.Context, owner uuid.UUID) ([]gen.ListOwnedEventsRow, error) {
	rows, err := s.q.ListOwnedEvents(ctx, owner)
	if err != nil {
		return nil, fmt.Errorf("list owned events: %w", err)
	}
	return rows, nil
}

// GetOwned returns one of this organizer's events with its tiers and history.
func (s *Store) GetOwned(ctx context.Context, owner uuid.UUID, slug string) (StaffDetail, error) {
	ev, err := s.q.GetOwnedEvent(ctx, gen.GetOwnedEventParams{Slug: slug, ApplicationID: owner})
	if errors.Is(err, pgx.ErrNoRows) {
		return StaffDetail{}, ErrNotFound
	}
	if err != nil {
		return StaffDetail{}, fmt.Errorf("get owned event: %w", err)
	}
	tiers, err := s.q.ListTicketTiers(ctx, ev.ID)
	if err != nil {
		return StaffDetail{}, fmt.Errorf("get owned event tiers: %w", err)
	}
	history, err := s.q.ListEventReviews(ctx, ev.ID)
	if err != nil {
		return StaffDetail{}, fmt.Errorf("get owned event history: %w", err)
	}
	return StaffDetail{Event: ev, Tiers: tiers, History: history}, nil
}

// OrganizerAct applies "submit" or "publish" to one of the organizer's own events.
func (s *Store) OrganizerAct(ctx context.Context, owner uuid.UUID, slug, action, actor string) (gen.Event, error) {
	return s.act(ctx, OrganizerActions, &owner, slug, action, nil, actor)
}

func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}