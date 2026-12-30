package orders

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"billevents/backend/internal/orders/gen"
)

// What a scan can end in.
const (
	Admitted    = "admitted"     // let them in; the ticket is now used
	AlreadyUsed = "already_used" // someone already came in on this ticket
	WrongEvent  = "wrong_event"  // a real ticket, for a different event
	Void        = "void"         // cancelled by the organizer or support
	Unknown     = "unknown"      // no such ticket
	Undone      = "undone"       // a mistaken check-in was reversed
	NotUsed     = "not_used"     // nothing to undo
)

// ScanResult is what the gate screen shows.
type ScanResult struct {
	Outcome  string
	TierName string
	Holder   string // the buyer's name, to greet them or compare with an ID
	OrderRef string
	UsedAt   *time.Time
}

type GateSummary struct {
	Slug, Title      string
	CheckedIn, Total int64
}

// gateEvent finds the event, only if this account owns it.
func gateEvent(ctx context.Context, q *gen.Queries, userID uuid.UUID, slug string) (gen.GetGateEventRow, error) {
	ev, err := q.GetGateEvent(ctx, gen.GetGateEventParams{Slug: slug, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ev, ErrNotFound // no such event, or not yours: the same answer
	}
	if err != nil {
		return ev, fmt.Errorf("gate event: %w", err)
	}
	return ev, nil
}

// Gate returns the door's running totals for one of the account's events.
func (s *Store) Gate(ctx context.Context, userID uuid.UUID, slug string) (GateSummary, error) {
	ev, err := gateEvent(ctx, s.q, userID, slug)
	if err != nil {
		return GateSummary{}, err
	}
	n, err := s.q.GateCounts(ctx, ev.ID)
	if err != nil {
		return GateSummary{}, fmt.Errorf("gate counts: %w", err)
	}
	return GateSummary{Slug: ev.Slug, Title: ev.Title, CheckedIn: n.CheckedIn, Total: n.Total}, nil
}

// CheckIn admits the holder of a ticket to one of the account's events.
func (s *Store) CheckIn(ctx context.Context, userID uuid.UUID, slug, code string) (ScanResult, error) {
	ev, err := gateEvent(ctx, s.q, userID, slug)
	if err != nil {
		return ScanResult{}, err
	}
	return s.checkIn(ctx, ev.ID, userID, code)
}

func (s *Store) checkIn(ctx context.Context, eventID, by uuid.UUID, code string) (ScanResult, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return ScanResult{}, fmt.Errorf("check in: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	tk, err := q.GetTicketForGate(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return ScanResult{Outcome: Unknown}, nil
	}
	if err != nil {
		return ScanResult{}, fmt.Errorf("check in: find: %w", err)
	}
	if tk.EventID != eventID {
		return ScanResult{Outcome: WrongEvent}, nil // say nothing about the other event
	}

	// The decision. If two phones scan at once, only one of them changes a row here.
	changed, err := q.UseTicket(ctx, tk.ID)
	if err != nil {
		return ScanResult{}, fmt.Errorf("check in: use: %w", err)
	}
	now, err := q.GetTicketForGate(ctx, code) // read it back: we want the real used_at
	if err != nil {
		return ScanResult{}, fmt.Errorf("check in: reread: %w", err)
	}

	res := ScanResult{TierName: tk.TierName, Holder: tk.ContactName, OrderRef: tk.OrderRef, UsedAt: now.UsedAt}
	switch {
	case changed == 1:
		res.Outcome = Admitted
	case now.Status == "used":
		res.Outcome = AlreadyUsed
	default:
		res.Outcome = Void
		return res, nil
	}
	if err := q.RecordScan(ctx, gen.RecordScanParams{TicketID: tk.ID, EventID: eventID, ScannedBy: by, Result: res.Outcome}); err != nil {
		return ScanResult{}, fmt.Errorf("check in: record: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ScanResult{}, fmt.Errorf("check in: commit: %w", err)
	}
	return res, nil
}

// UndoCheckIn reverses a check-in made by mistake. The logbook keeps both lines.
func (s *Store) UndoCheckIn(ctx context.Context, userID uuid.UUID, slug, code string) (ScanResult, error) {
	ev, err := gateEvent(ctx, s.q, userID, slug)
	if err != nil {
		return ScanResult{}, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return ScanResult{}, fmt.Errorf("undo check-in: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	tk, err := q.GetTicketForGate(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return ScanResult{Outcome: Unknown}, nil
	}
	if err != nil {
		return ScanResult{}, fmt.Errorf("undo check-in: find: %w", err)
	}
	if tk.EventID != ev.ID {
		return ScanResult{Outcome: WrongEvent}, nil
	}
	res := ScanResult{TierName: tk.TierName, Holder: tk.ContactName, OrderRef: tk.OrderRef}
	changed, err := q.UnuseTicket(ctx, tk.ID)
	if err != nil {
		return ScanResult{}, fmt.Errorf("undo check-in: %w", err)
	}
	if changed == 0 {
		res.Outcome = NotUsed
		return res, nil
	}
	res.Outcome = Undone
	if err := q.RecordScan(ctx, gen.RecordScanParams{TicketID: tk.ID, EventID: ev.ID, ScannedBy: userID, Result: Undone}); err != nil {
		return ScanResult{}, fmt.Errorf("undo check-in: record: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ScanResult{}, fmt.Errorf("undo check-in: commit: %w", err)
	}
	return res, nil
}
