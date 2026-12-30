package events

import (
	"context"
	"fmt"

	"billevents/backend/internal/events/gen"
)

// ListAllReviews returns one page of the audit trail across ALL events, newest first.
// beforeID = 0 starts from the newest. The second value is the bookmark for the
// next page, or 0 when there are no more.
func (s *Store) ListAllReviews(ctx context.Context, beforeID int64, limit int) ([]gen.ListAllEventReviewsRow, int64, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	// Ask for one extra row: if it comes back, there is another page.
	rows, err := s.q.ListAllEventReviews(ctx, gen.ListAllEventReviewsParams{BeforeID: beforeID, MaxRows: int32(limit + 1)})
	if err != nil {
		return nil, 0, fmt.Errorf("list event reviews: %w", err)
	}
	var next int64
	if len(rows) > limit {
		rows = rows[:limit]
		next = rows[len(rows)-1].ID
	}
	return rows, next, nil
}
