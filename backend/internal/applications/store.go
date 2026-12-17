package applications

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"billevents/backend/internal/applications/gen"
)

// ErrNotFound is OUR simple error, so the rest of the app never needs to know about pgx.
var ErrNotFound = errors.New("application not found")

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