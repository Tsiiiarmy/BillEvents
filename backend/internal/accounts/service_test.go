package accounts

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"

	"billevents/backend/internal/database"
)

func testService(t *testing.T) *Service {
	t.Helper()
	_ = godotenv.Load("../../.env")
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("TEST_DATABASE_URL is not a valid connection string")
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatalf("refusing to run: database %q does not end in _test", cfg.ConnConfig.Database)
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
		if _, err := pool.Exec(ctx, `TRUNCATE staff_role_changes, sign_ins, sessions, users`); err != nil {
		t.Fatalf("empty tables (did you run the migrations on the test database?): %v", err)
	}
	return newWithCost(pool, bcrypt.MinCost) // the cheapest setting: tests must be fast
}

const pw = "correct horse battery"

func TestSignUpThenSignIn(t *testing.T) {
	s := testService(t)
	ctx := context.Background()

	u, err := s.SignUp(ctx, "Abebe Kebede", "abebe@example.com", "+251911234567", pw)
	if err != nil {
		t.Fatalf("SignUp: %v", err)
	}
	if u.Role != "customer" {
		t.Errorf("role = %q: a new account must be a customer", u.Role)
	}

	// The password itself must not be anywhere in the table.
	var stored string
	if err := s.db.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, u.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, pw) || !strings.HasPrefix(stored, "$2") {
		t.Errorf("stored %q: want a bcrypt hash, never the password", stored)
	}

	for _, id := range []string{"abebe@example.com", "+251911234567"} {
		if got, err := s.SignIn(ctx, id, pw); err != nil || got.ID != u.ID {
			t.Errorf("sign in with %s: %v", id, err)
		}
	}
	for name, try := range map[string][2]string{
		"wrong password":  {"abebe@example.com", "wrong password!"},
		"unknown account": {"nobody@example.com", pw},
	} {
		if _, err := s.SignIn(ctx, try[0], try[1]); !errors.Is(err, ErrBadCredentials) {
			t.Errorf("%s: err = %v, want ErrBadCredentials", name, err)
		}
	}
}

func TestSignUpRefusesDuplicates(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	if _, err := s.SignUp(ctx, "Abebe", "abebe@example.com", "+251911234567", pw); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SignUp(ctx, "Other", "abebe@example.com", "+251922222222", pw); !errors.Is(err, ErrEmailTaken) {
		t.Errorf("same email: err = %v, want ErrEmailTaken", err)
	}
	if _, err := s.SignUp(ctx, "Other", "other@example.com", "+251911234567", pw); !errors.Is(err, ErrPhoneTaken) {
		t.Errorf("same phone: err = %v, want ErrPhoneTaken", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	u, _ := s.SignUp(ctx, "Abebe", "abebe@example.com", "+251911234567", pw)

	token, _, err := s.StartSession(ctx, u.ID, time.Hour)
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if got, err := s.UserForSession(ctx, token); err != nil || got.ID != u.ID {
		t.Fatalf("UserForSession: %v", err)
	}
	if _, err := s.UserForSession(ctx, "made-up-ticket"); !errors.Is(err, ErrNoSession) {
		t.Errorf("a made-up ticket: err = %v, want ErrNoSession", err)
	}

	// The table holds the fingerprint, not the ticket.
	var n int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE token_hash = $1`, []byte(token)).Scan(&n); err != nil || n != 0 {
		t.Errorf("the raw ticket was found in the table (n=%d err=%v)", n, err)
	}

	// An expired ticket is worthless.
	old, _, _ := s.StartSession(ctx, u.ID, -time.Minute)
	if _, err := s.UserForSession(ctx, old); !errors.Is(err, ErrNoSession) {
		t.Errorf("an expired ticket: err = %v, want ErrNoSession", err)
	}

	// Signing out kills the ticket at once.
	if err := s.EndSession(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserForSession(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Errorf("after sign-out: err = %v, want ErrNoSession", err)
	}
}

func TestChangePasswordSignsOutOtherBrowsers(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	u, _ := s.SignUp(ctx, "Abebe", "abebe@example.com", "+251911234567", pw)
	laptop, _, _ := s.StartSession(ctx, u.ID, time.Hour)
	stolen, _, _ := s.StartSession(ctx, u.ID, time.Hour)

	if err := s.ChangePassword(ctx, u.ID, "not my password", "a brand new one", laptop); !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("wrong current password: err = %v, want ErrBadCredentials", err)
	}
	if err := s.ChangePassword(ctx, u.ID, pw, "a brand new one", laptop); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if _, err := s.UserForSession(ctx, laptop); err != nil {
		t.Error("the browser that changed the password must stay signed in")
	}
	if _, err := s.UserForSession(ctx, stolen); !errors.Is(err, ErrNoSession) {
		t.Error("every other browser must be signed out")
	}
	if _, err := s.SignIn(ctx, "abebe@example.com", pw); !errors.Is(err, ErrBadCredentials) {
		t.Error("the old password must stop working")
	}
	if _, err := s.SignIn(ctx, "abebe@example.com", "a brand new one"); err != nil {
		t.Errorf("the new password must work: %v", err)
	}
}