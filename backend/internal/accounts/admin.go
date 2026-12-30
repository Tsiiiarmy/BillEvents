package accounts

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	"billevents/backend/internal/accounts/gen"
)

// UserCursor is a bookmark in the accounts list: "continue with accounts older than this one".
type UserCursor struct {
	Before time.Time
	ID     uuid.UUID
}

// "Older than the far future" = every account: the starting point for page one.
var newest = UserCursor{
	Before: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC),
	ID:     uuid.MustParse("ffffffff-ffff-ffff-ffff-ffffffffffff"),
}

// ListUsers returns one page of accounts, newest first. Staff only.
// search may be empty. before nil = the first page.
func (s *Service) ListUsers(ctx context.Context, search string, before *UserCursor, limit int) ([]gen.ListUsersRow, *UserCursor, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	from := newest
	if before != nil {
		from = *before
	}
	var filter *string
	if search != "" {
		filter = &search
	}
	rows, err := s.q.ListUsers(ctx, gen.ListUsersParams{
		BeforeTime: from.Before, BeforeID: from.ID, Search: filter, MaxRows: int32(limit + 1),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list users: %w", err)
	}
	var next *UserCursor
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = &UserCursor{Before: last.CreatedAt, ID: last.ID}
	}
	return rows, next, nil
}

// UserStats counts accounts and sign-ins for the back office.
func (s *Service) UserStats(ctx context.Context) (gen.CountUserStatsRow, error) {
	row, err := s.q.CountUserStats(ctx)
	if err != nil {
		return gen.CountUserStatsRow{}, fmt.Errorf("user stats: %w", err)
	}
	return row, nil
}

// ListSignIns returns recent sign-ins, newest first, plus the bookmark for older ones (0 = no more).
func (s *Service) ListSignIns(ctx context.Context, beforeID int64, limit int) ([]gen.ListSignInsRow, int64, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	if beforeID <= 0 {
		beforeID = math.MaxInt64
	}
	rows, err := s.q.ListSignIns(ctx, gen.ListSignInsParams{BeforeID: beforeID, MaxRows: int32(limit + 1)})
	if err != nil {
		return nil, 0, fmt.Errorf("list sign-ins: %w", err)
	}
	var next int64
	if len(rows) > limit {
		rows = rows[:limit]
		next = rows[len(rows)-1].ID
	}
	return rows, next, nil
}
