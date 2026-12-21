package events

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/google/uuid"

	"billevents/backend/internal/events/gen"
	
)

var (
	// ErrNotAllowed: the event's current status does not permit this action
	// (often because another staff member acted a moment ago).
	ErrNotAllowed    = errors.New("action not allowed in the event's current status")
	ErrUnknownAction = errors.New("unknown action")
)

// Rule is one line of the state machine.
type Rule struct {
	From      []string
	To        string
	NeedsNote bool
}

// Actions is the WHOLE state machine for staff. Not listed = not allowed.
var Actions = map[string]Rule{
	"approve":         {From: []string{"pending_review"}, To: "approved"},
	"request_changes": {From: []string{"pending_review"}, To: "changes_required", NeedsNote: true},
	"reject":          {From: []string{"pending_review"}, To: "rejected", NeedsNote: true},
	"publish":         {From: []string{"approved"}, To: "published"},
	"unpublish":       {From: []string{"published", "sold_out"}, To: "approved", NeedsNote: true},
}

const (
	ActionFeature   = "feature"
	ActionUnfeature = "unfeature"
)

// KnownAction reports whether the action exists, and whether it needs a note.
func KnownAction(action string) (needsNote, ok bool) {
	if action == ActionFeature || action == ActionUnfeature {
		return false, true
	}
	rule, ok := Actions[action]
	return rule.NeedsNote, ok
}

// Statuses lists every event status, for validating filters.
var Statuses = []string{"draft", "pending_review", "changes_required", "rejected", "approved", "published", "sold_out", "ended"}

// StaffDetail is everything an organizer or a reviewer sees on one event,
// including ticket quantities.
type StaffDetail struct {
	Event   gen.Event
	Tiers   []gen.ListTicketTiersFullRow
	Images  []gen.ListEventImagesRow
	History []gen.ListEventReviewsRow
}

// ListAll returns one page of events with this status (any status), soonest first.
func (s *Store) ListAll(ctx context.Context, status string, after Cursor, limit int) ([]gen.ListStaffEventsRow, *Cursor, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	rows, err := s.q.ListStaffEvents(ctx, gen.ListStaffEventsParams{
		Status: status, AfterTime: after.After, AfterID: after.ID, MaxRows: int32(limit + 1),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list staff events: %w", err)
	}
	var next *Cursor
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = &Cursor{After: last.StartsAt, ID: last.ID}
	}
	return rows, next, nil
}

// CountByStatus returns how many events are in each status.
func (s *Store) CountByStatus(ctx context.Context) (map[string]int64, error) {
	rows, err := s.q.CountEventsByStatus(ctx)
	if err != nil {
		return nil, fmt.Errorf("count events: %w", err)
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.Status] = r.Total
	}
	return out, nil
}

// detail loads the tiers, photos and history that go with an event.
func (s *Store) detail(ctx context.Context, ev gen.Event) (StaffDetail, error) {
	tiers, err := s.q.ListTicketTiersFull(ctx, ev.ID)
	if err != nil {
		return StaffDetail{}, fmt.Errorf("event tiers: %w", err)
	}
	images, err := s.q.ListEventImages(ctx, ev.ID)
	if err != nil {
		return StaffDetail{}, fmt.Errorf("event images: %w", err)
	}
	history, err := s.q.ListEventReviews(ctx, ev.ID)
	if err != nil {
		return StaffDetail{}, fmt.Errorf("event history: %w", err)
	}
	return StaffDetail{Event: ev, Tiers: tiers, Images: images, History: history}, nil
}

// GetAny finds one event in ANY status. Staff only.
func (s *Store) GetAny(ctx context.Context, slug string) (StaffDetail, error) {
	ev, err := s.q.GetEventBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return StaffDetail{}, ErrNotFound
	}
	if err != nil {
		return StaffDetail{}, fmt.Errorf("get event: %w", err)
	}
	return s.detail(ctx, ev)
}

// Act applies one STAFF action.
func (s *Store) Act(ctx context.Context, slug, action string, note *string, reviewer string) (gen.Event, error) {
	return s.act(ctx, Actions, nil, slug, action, note, reviewer)
}

// act is the one place an event's status changes. Lock the row, check the rules,
// change it, write the history line: all in ONE transaction.
// owner == nil means staff; otherwise the event must belong to that owner.
func (s *Store) act(ctx context.Context, rules map[string]Rule, owner *uuid.UUID, slug, action string, note *string, actor string) (gen.Event, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return gen.Event{}, fmt.Errorf("act: begin: %w", err)
	}
	defer tx.Rollback(ctx) // harmless after Commit; also releases the row lock

	q := s.q.WithTx(tx)

	var ev gen.Event // from here on, nobody else can change this event
	if owner == nil {
		ev, err = q.GetEventForUpdate(ctx, slug)
	} else {
		ev, err = q.GetOwnedEventForUpdate(ctx, gen.GetOwnedEventForUpdateParams{Slug: slug, ApplicationID: *owner})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return gen.Event{}, ErrNotFound // not there, or not yours: the answer is the same
	}
	if err != nil {
		return gen.Event{}, fmt.Errorf("act: lock: %w", err)
	}

	var updated gen.Event
	if owner == nil && (action == ActionFeature || action == ActionUnfeature) {
		want := action == ActionFeature
		if ev.Status != "published" || ev.Featured == want {
			return gen.Event{}, ErrNotAllowed
		}
		updated, err = q.SetEventFeatured(ctx, gen.SetEventFeaturedParams{ID: ev.ID, Featured: want})
	} else {
		rule, ok := rules[action]
		if !ok {
			return gen.Event{}, ErrUnknownAction
		}
		if !slices.Contains(rule.From, ev.Status) {
			return gen.Event{}, ErrNotAllowed
		}
		updated, err = q.SetEventStatus(ctx, gen.SetEventStatusParams{ID: ev.ID, Status: rule.To})
	}
	if err != nil {
		return gen.Event{}, fmt.Errorf("act: update: %w", err)
	}

	if err := q.InsertEventReview(ctx, gen.InsertEventReviewParams{
		EventID: ev.ID, Action: action, FromStatus: ev.Status, ToStatus: updated.Status, Note: note, Reviewer: actor,
	}); err != nil {
		return gen.Event{}, fmt.Errorf("act: audit: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return gen.Event{}, fmt.Errorf("act: commit: %w", err)
	}
	return updated, nil
}