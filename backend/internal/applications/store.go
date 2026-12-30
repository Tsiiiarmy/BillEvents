package applications

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"billevents/backend/internal/applications/gen"
)

// ErrNotFound is OUR simple error, so the rest of the app never needs to know about pgx.
var ErrNotFound = errors.New("application not found")

// ErrNotPending: the application was already decided (maybe by another reviewer a second ago).
var ErrNotPending = errors.New("application is not pending")

const maxRefAttempts = 3

// Store is the ONE place that reads and writes applications.
type Store struct {
	q      *gen.Queries  // the robot's functions
	db     *pgxpool.Pool // the pool (tests use it directly)
	newRef func() string // makes refs; tests can swap it
}

func NewStore(db *pgxpool.Pool) *Store {
	return &Store{q: gen.New(db), db: db, newRef: NewRef}
}

// Create saves a new application (status "pending") and returns it as saved.
// Any Ref the caller sends is ignored: only the store makes refs.
func (s *Store) Create(ctx context.Context, in gen.CreateApplicationParams) (gen.OrganizerApplication, error) {
	if len(in.Answers) == 0 {
		in.Answers = []byte("{}") // column is NOT NULL: "no answers" = empty object
	}

	for attempt := 0; attempt < maxRefAttempts; attempt++ {
		in.Ref = s.newRef()
		app, err := s.q.CreateApplication(ctx, in)
		if err == nil {
			return app, nil
		}
		if isUniqueViolation(err, "organizer_applications_ref_key") {
			continue // that ref is taken (very rare): roll the dice again
		}
		return gen.OrganizerApplication{}, fmt.Errorf("create application: %w", err)
	}
	return gen.OrganizerApplication{}, errors.New("create application: could not make a unique ref")
}

// GetByRef finds one application, or returns ErrNotFound.
func (s *Store) GetByRef(ctx context.Context, ref string) (gen.OrganizerApplication, error) {
	app, err := s.q.GetApplicationByRef(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return gen.OrganizerApplication{}, ErrNotFound
	}
	if err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("get application: %w", err)
	}
	return app, nil
}

// ListPending returns the back office queue: pending applications, oldest first.
func (s *Store) ListPending(ctx context.Context, limit int) ([]gen.ListPendingApplicationsRow, error) {
	if limit < 1 || limit > 100 {
		limit = 20 // never let anyone ask for "everything"
	}
	list, err := s.q.ListPendingApplications(ctx, int32(limit))
	if err != nil {
		return nil, fmt.Errorf("list pending applications: %w", err)
	}
	return list, nil
}

// isUniqueViolation: is this PostgreSQL's "already exists" error (23505) on this rule?
func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

// Decide records a reviewer's decision. Both changes (the status AND the audit line)
// happen in ONE transaction: all or nothing.
func (s *Store) Decide(ctx context.Context, ref, decision string, note *string, reviewer string) (gen.OrganizerApplication, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("decide: begin: %w", err)
	}
	defer tx.Rollback(ctx) // throws the box away unless Commit ran first (harmless after Commit)

	q := s.q.WithTx(tx) // the robot's functions, but inside our transaction

	app, err := q.DecideApplication(ctx, gen.DecideApplicationParams{
		ToStatus: decision, ReviewNote: note, Ref: ref,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Nothing changed. Why? Either the ref doesn't exist, or it's no longer pending.
		if _, err := q.GetApplicationByRef(ctx, ref); errors.Is(err, pgx.ErrNoRows) {
			return gen.OrganizerApplication{}, ErrNotFound
		}
		return gen.OrganizerApplication{}, ErrNotPending
	}
	if err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("decide: update: %w", err)
	}

	if err := q.InsertApplicationReview(ctx, gen.InsertApplicationReviewParams{
		ApplicationID: app.ID, FromStatus: "pending", ToStatus: decision, Note: note, Reviewer: reviewer,
	}); err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("decide: audit: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return gen.OrganizerApplication{}, fmt.Errorf("decide: commit: %w", err)
	}
	return app, nil
}

// Cursor is a bookmark in the queue: "continue after this application".
type Cursor struct {
	After time.Time
	ID    uuid.UUID
}

// ListQueue returns one page of applications with this status, oldest first,
// plus the bookmark for the next page (nil when there is no next page).
func (s *Store) ListQueue(ctx context.Context, status string, after Cursor, limit int) ([]gen.ListApplicationQueueRow, *Cursor, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	// Ask for ONE extra row: if it comes back, we know there is a next page.
	rows, err := s.q.ListApplicationQueue(ctx, gen.ListApplicationQueueParams{
		Status: status, AfterTime: after.After, AfterID: after.ID, MaxRows: int32(limit + 1),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list queue: %w", err)
	}

	var next *Cursor
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = &Cursor{After: last.SubmittedAt, ID: last.ID}
	}
	return rows, next, nil
}

// CountByStatus returns how many applications are in each status.
func (s *Store) CountByStatus(ctx context.Context) (map[string]int64, error) {
	rows, err := s.q.CountApplicationsByStatus(ctx)
	if err != nil {
		return nil, fmt.Errorf("count by status: %w", err)
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.Status] = r.Total
	}
	return out, nil
}

// ListReviews returns one page of the audit trail, newest first, plus the
// bookmark for the next page (0 = no more pages).
// ref "" = every application. beforeID 0 = start from the newest.
func (s *Store) ListReviews(ctx context.Context, ref string, beforeID int64, limit int) ([]gen.ListReviewsRow, int64, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	if beforeID <= 0 {
		beforeID = math.MaxInt64
	}
	var refFilter *string
	if ref != "" {
		refFilter = &ref
	}
	rows, err := s.q.ListReviews(ctx, gen.ListReviewsParams{
		BeforeID: beforeID, Ref: refFilter, MaxRows: int32(limit + 1),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list reviews: %w", err)
	}
	var next int64
	if len(rows) > limit {
		rows = rows[:limit]
		next = rows[len(rows)-1].ID
	}
	return rows, next, nil
}
