package fayda

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrNotVerified: this account has not been through Fayda yet.
var ErrNotVerified = errors.New("fayda: account not verified")

// DB is the little we need from the database. The connection pool fits.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Verified is what we keep about a verified account.
type Verified struct {
	Sub        string
	FullName   string
	Birthdate  *time.Time
	Phone      *string
	VerifiedAt time.Time
}

type Store struct{ db DB }

func NewStore(db DB) *Store { return &Store{db: db} }

// Save records what Fayda said about this account. Verifying again replaces it.
func (s *Store) Save(ctx context.Context, userID uuid.UUID, id Identity) error {
	var phone *string
	if id.Phone != "" {
		phone = &id.Phone
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO identity_verifications (user_id, fayda_sub, full_name, birthdate, phone)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id) DO UPDATE
		SET fayda_sub = EXCLUDED.fayda_sub, full_name = EXCLUDED.full_name,
		    birthdate = EXCLUDED.birthdate, phone = EXCLUDED.phone, verified_at = now()`,
		userID, id.Sub, id.FullName, id.Birthdate, phone)
	if err != nil {
		return fmt.Errorf("save identity: %w", err)
	}
	return nil
}

// Get returns what Fayda said about this account, or ErrNotVerified.
func (s *Store) Get(ctx context.Context, userID uuid.UUID) (Verified, error) {
	var v Verified
	err := s.db.QueryRow(ctx, `
		SELECT fayda_sub, full_name, birthdate, phone, verified_at
		FROM identity_verifications WHERE user_id = $1`, userID).
		Scan(&v.Sub, &v.FullName, &v.Birthdate, &v.Phone, &v.VerifiedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Verified{}, ErrNotVerified
	}
	if err != nil {
		return Verified{}, fmt.Errorf("get identity: %w", err)
	}
	return v, nil
}
