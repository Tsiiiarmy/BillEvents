// Package accounts is BillEvents' own login: users, passwords and sessions.
// The rest of the app talks to it through a small interface, so BillPay's
// login service could replace it later without touching anything else.
package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"billevents/backend/internal/accounts/gen"
)

var (
	ErrEmailTaken = errors.New("email is already registered")
	ErrPhoneTaken = errors.New("phone is already registered")
	// ErrBadCredentials deliberately doesn't say WHICH part was wrong.
	ErrBadCredentials = errors.New("wrong email, phone or password")
	ErrNoSession      = errors.New("no valid session")
)

// User is what the rest of the app may know about a person. No password hash in here.
type User struct {
	ID        uuid.UUID
	Name      string
	Email     string
	Phone     string
	Role      string
	CreatedAt time.Time
}

func toUser(u gen.User) User {
	return User{ID: u.ID, Name: u.Name, Email: u.Email, Phone: u.Phone, Role: u.Role, CreatedAt: u.CreatedAt}
}

// bcrypt's work factor. Each +1 doubles the time one guess costs an attacker (and us).
const passwordCost = 12

type Service struct {
	q     *gen.Queries
	db    *pgxpool.Pool
	cost  int
	dummy []byte // a hash of nothing useful; see SignIn
}

func New(db *pgxpool.Pool) *Service { return newWithCost(db, passwordCost) }

func newWithCost(db *pgxpool.Pool, cost int) *Service {
	dummy, err := bcrypt.GenerateFromPassword([]byte("not a real password"), cost)
	if err != nil {
		panic("bcrypt failed: " + err.Error())
	}
	return &Service{q: gen.New(db), db: db, cost: cost, dummy: dummy}
}

// SignUp creates an account. email must already be lowercase, phone already +251….
func (s *Service) SignUp(ctx context.Context, name, email, phone, password string) (User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost) // salts it for us
	if err != nil {
		return User{}, fmt.Errorf("sign up: hash password: %w", err)
	}
	u, err := s.q.CreateUser(ctx, gen.CreateUserParams{Name: name, Email: email, Phone: phone, PasswordHash: string(hash)})
	if err != nil {
		return User{}, taken(err, "sign up")
	}
	return toUser(u), nil
}

// SignIn checks an email or phone together with a password.
func (s *Service) SignIn(ctx context.Context, identifier, password string) (User, error) {
	var u gen.User
	var err error
	if strings.Contains(identifier, "@") {
		u, err = s.q.GetUserByEmail(ctx, identifier)
	} else {
		u, err = s.q.GetUserByPhone(ctx, identifier)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		// Unknown account: do the slow comparison anyway. Otherwise a fast "no" would
		// tell an attacker which emails are registered, just by timing the answer.
		_ = bcrypt.CompareHashAndPassword(s.dummy, []byte(password))
		return User{}, ErrBadCredentials
	}
	if err != nil {
		return User{}, fmt.Errorf("sign in: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return User{}, ErrBadCredentials
	}
	return toUser(u), nil
}

func fingerprint(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// StartSession makes a session ticket and records the sign-in.
// The ticket is returned once; only its fingerprint is stored.
// The session and its record are saved together: no session without a trace.
func (s *Service) StartSession(ctx context.Context, userID uuid.UUID, ttl time.Duration) (string, time.Time, error) {
	b := make([]byte, 32) // 256 random bits: cannot be guessed
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	expires := time.Now().Add(ttl)

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("start session: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	if err := q.DeleteExpiredSessions(ctx, userID); err != nil { // tidy up this user's old tickets
		return "", time.Time{}, fmt.Errorf("start session: tidy: %w", err)
	}
	if err := q.CreateSession(ctx, gen.CreateSessionParams{TokenHash: fingerprint(token), UserID: userID, ExpiresAt: expires}); err != nil {
		return "", time.Time{}, fmt.Errorf("start session: %w", err)
	}
	if err := q.RecordSignIn(ctx, userID); err != nil {
		return "", time.Time{}, fmt.Errorf("start session: record: %w", err)
	}
	if err := q.TouchLastSignIn(ctx, userID); err != nil {
		return "", time.Time{}, fmt.Errorf("start session: last sign-in: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", time.Time{}, fmt.Errorf("start session: commit: %w", err)
	}
	return token, expires, nil
}

// UserForSession finds who a ticket belongs to, or ErrNoSession.
func (s *Service) UserForSession(ctx context.Context, token string) (User, error) {
	u, err := s.q.GetSessionUser(ctx, fingerprint(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSession
	}
	if err != nil {
		return User{}, fmt.Errorf("session lookup: %w", err)
	}
	return toUser(u), nil
}

// EndSession signs one browser out. An unknown ticket is not an error.
func (s *Service) EndSession(ctx context.Context, token string) error {
	if err := s.q.DeleteSession(ctx, fingerprint(token)); err != nil {
		return fmt.Errorf("end session: %w", err)
	}
	return nil
}

// UpdateProfile changes a user's name, email and phone.
func (s *Service) UpdateProfile(ctx context.Context, id uuid.UUID, name, email, phone string) (User, error) {
	u, err := s.q.UpdateUserProfile(ctx, gen.UpdateUserProfileParams{ID: id, Name: name, Email: email, Phone: phone})
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSession
	}
	if err != nil {
		return User{}, taken(err, "update profile")
	}
	return toUser(u), nil
}

// ChangePassword needs the current password, and then signs out every OTHER browser:
// if someone else got in, changing the password throws them out.
func (s *Service) ChangePassword(ctx context.Context, id uuid.UUID, current, next, keepToken string) error {
	u, err := s.q.GetUserByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoSession
	}
	if err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(current)) != nil {
		return ErrBadCredentials
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), s.cost)
	if err != nil {
		return fmt.Errorf("change password: hash: %w", err)
	}
	if err := s.q.SetUserPassword(ctx, gen.SetUserPasswordParams{ID: id, PasswordHash: string(hash)}); err != nil {
		return fmt.Errorf("change password: save: %w", err)
	}
	if err := s.q.DeleteOtherSessions(ctx, gen.DeleteOtherSessionsParams{UserID: id, TokenHash: fingerprint(keepToken)}); err != nil {
		return fmt.Errorf("change password: sign out others: %w", err)
	}
	return nil
}

// taken turns PostgreSQL's "already exists" into our own errors.
func taken(err error, doing string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "users_email_key":
			return ErrEmailTaken
		case "users_phone_key":
			return ErrPhoneTaken
		}
	}
	return fmt.Errorf("%s: %w", doing, err)
}
