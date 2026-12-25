package orders

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"billevents/backend/internal/orders/gen"
)

// Bookmark marks where a page of orders ended.
type Bookmark struct {
	At time.Time
	ID uuid.UUID
}

type StaffFilter struct {
	Status string    // "" = every status
	Query  string    // "" = no search
	After  *Bookmark // nil = the first page
	Limit  int
}

// likeEscaper makes % and _ in a search ordinary characters, so searching
// "50%_off" finds that text instead of meaning "anything".
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// StaffList returns up to Limit+1 orders, newest first. The extra one tells
// the caller whether there is another page.
func (s *Store) StaffList(ctx context.Context, f StaffFilter) ([]gen.StaffListOrdersRow, error) {
	q := strings.TrimSpace(f.Query)
	p := gen.StaffListOrdersParams{
		Status:  f.Status,
		Exact:   strings.ToUpper(q), // order refs and ticket codes are upper case
		Pattern: "%" + likeEscaper.Replace(q) + "%",
		N:       int32(f.Limit + 1),
	}
	if f.After != nil {
		p.HasCursor, p.BeforeAt, p.BeforeID = true, f.After.At, f.After.ID
	}
	rows, err := s.q.StaffListOrders(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("staff list orders: %w", err)
	}
	return rows, nil
}

func (s *Store) StaffStats(ctx context.Context) (gen.StaffOrderStatsRow, error) {
	st, err := s.q.StaffOrderStats(ctx)
	if err != nil {
		return st, fmt.Errorf("staff order stats: %w", err)
	}
	return st, nil
}

// StaffDetail is one order as support staff see it: who bought it, and its story at the door.
type StaffDetail struct {
	Detail
	AccountName, AccountEmail string
	Scans                     []gen.ListOrderScansRow
}

func (s *Store) StaffGet(ctx context.Context, ref string) (StaffDetail, error) {
	row, err := s.q.StaffGetOrder(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return StaffDetail{}, ErrNotFound
	}
	if err != nil {
		return StaffDetail{}, fmt.Errorf("staff get order: %w", err)
	}
	d, err := s.detail(ctx, row.Order)
	if err != nil {
		return StaffDetail{}, err
	}
	scans, err := s.q.ListOrderScans(ctx, row.Order.ID)
	if err != nil {
		return StaffDetail{}, fmt.Errorf("staff get order: scans: %w", err)
	}
	return StaffDetail{Detail: d, AccountName: row.AccountName, AccountEmail: row.AccountEmail, Scans: scans}, nil
}


// StaffGateEvents returns how the door of every event with tickets is going.
func (s *Store) StaffGateEvents(ctx context.Context) ([]gen.StaffGateEventsRow, error) {
	rows, err := s.q.StaffGateEvents(ctx)
	if err != nil {
		return nil, fmt.Errorf("staff gate events: %w", err)
	}
	return rows, nil
}

// StaffRecentScans returns the latest scans across all doors, newest first.
func (s *Store) StaffRecentScans(ctx context.Context) ([]gen.StaffRecentScansRow, error) {
	rows, err := s.q.StaffRecentScans(ctx)
	if err != nil {
		return nil, fmt.Errorf("staff recent scans: %w", err)
	}
	return rows, nil
}

// StaffOrganizers returns every approved organizer with their event counts.
// It lives here, beside the other back-office reads, although it is about
// applications: it only reads, and it needs the events tables too.
func (s *Store) StaffOrganizers(ctx context.Context) ([]gen.StaffOrganizersRow, error) {
	rows, err := s.q.StaffOrganizers(ctx)
	if err != nil {
		return nil, fmt.Errorf("staff organizers: %w", err)
	}
	return rows, nil
}