package accounts

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"billevents/backend/internal/accounts/gen"
)

// ResetTTL is how long a password link works.
const ResetTTL = 30 * time.Minute

const maxResetsPerDay = 5 // per account, so nobody can flood someone's phone

var (
	ErrBadReset      = errors.New("this reset link is wrong, used or expired")
	ErrTooManyResets = errors.New("too many reset links today")
)

// StartReset makes a one-time token for the account with this email or phone.
// The token is returned once; only its fingerprint is stored.
func (s *Service) StartReset(ctx context.Context, identifier string) (User, string, error) {
	var u gen.User
	var err error
	if strings.Contains(identifier, "@") {
		u, err = s.q.GetUserByEmail(ctx, identifier)
	} else {
		u, err = s.q.GetUserByPhone(ctx, identifier)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", ErrNoSuchUser
	}
	if err != nil {
		return User{}, "", fmt.Errorf("start reset: %w", err)
	}

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return User{}, "", fmt.Errorf("start reset: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(b)

	if _, err := s.db.Exec(ctx, `DELETE FROM password_resets WHERE created_at < now() - interval '2 days'`); err != nil {
		return User{}, "", fmt.Errorf("start reset: tidy: %w", err)
	}
	done, err := s.db.Exec(ctx, `
		INSERT INTO password_resets (token_hash, user_id, expires_at)
		SELECT $1::bytea, $2::uuid, $3::timestamptz
		WHERE (SELECT count(*) FROM password_resets
		       WHERE user_id = $2::uuid AND created_at > now() - interval '1 day') < $4::bigint`,
		fingerprint(token), u.ID, time.Now().Add(ResetTTL), int64(maxResetsPerDay))
	if err != nil {
		return User{}, "", fmt.Errorf("start reset: save: %w", err)
	}
	if done.RowsAffected() == 0 {
		return User{}, "", ErrTooManyResets
	}
	return toUser(u), token, nil
}

// ResetPassword sets a new password. The link then stops working, and so does every
// other link and every signed-in browser of this account.
func (s *Service) ResetPassword(ctx context.Context, token, password string) (User, error) {
	// A cheap look first: made-up links must not cost us a slow password hash.
	var ok bool
	if err := s.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM password_resets WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now())`,
		fingerprint(token)).Scan(&ok); err != nil {
		return User{}, fmt.Errorf("reset password: %w", err)
	}
	if !ok {
		return User{}, ErrBadReset
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if err != nil {
		return User{}, fmt.Errorf("reset password: hash: %w", err)
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return User{}, fmt.Errorf("reset password: begin: %w", err)
	}
	defer tx.Rollback(ctx)

	// Check and use in ONE step: two clicks at the same moment, one winner.
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		UPDATE password_resets SET used_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		RETURNING user_id`, fingerprint(token)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrBadReset
	}
	if err != nil {
		return User{}, fmt.Errorf("reset password: use link: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE password_resets SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`, id); err != nil {
		return User{}, fmt.Errorf("reset password: close other links: %w", err)
	}
	q := s.q.WithTx(tx)
	if err := q.SetUserPassword(ctx, gen.SetUserPasswordParams{ID: id, PasswordHash: string(hash)}); err != nil {
		return User{}, fmt.Errorf("reset password: save: %w", err)
	}
	if err := q.DeleteUserSessions(ctx, id); err != nil {
		return User{}, fmt.Errorf("reset password: sign out: %w", err)
	}
	u, err := q.GetUserByID(ctx, id)
	if err != nil {
		return User{}, fmt.Errorf("reset password: read: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, fmt.Errorf("reset password: commit: %w", err)
	}
	return toUser(u), nil
}
