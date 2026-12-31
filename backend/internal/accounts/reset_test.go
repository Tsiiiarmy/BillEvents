package accounts

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPasswordReset(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	u, err := s.SignUp(ctx, "Abebe", "abebe@example.com", "+251911234567", pw)
	if err != nil {
		t.Fatal(err)
	}
	browser, _, _ := s.StartSession(ctx, u.ID, time.Hour)

	if _, _, err := s.StartReset(ctx, "nobody@example.com"); !errors.Is(err, ErrNoSuchUser) {
		t.Errorf("unknown account: err = %v", err)
	}
	_, first, err := s.StartReset(ctx, "abebe@example.com")
	if err != nil {
		t.Fatal(err)
	}
	_, second, err := s.StartReset(ctx, "+251911234567")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.ResetPassword(ctx, "made-up", "a brand new one"); !errors.Is(err, ErrBadReset) {
		t.Errorf("made-up link: err = %v", err)
	}
	if _, err := s.ResetPassword(ctx, first, "a brand new one"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	for name, link := range map[string]string{"the same link again": first, "an older link": second} {
		if _, err := s.ResetPassword(ctx, link, "another one here"); !errors.Is(err, ErrBadReset) {
			t.Errorf("%s: err = %v, want ErrBadReset", name, err)
		}
	}
	if _, err := s.UserForSession(ctx, browser); !errors.Is(err, ErrNoSession) {
		t.Error("a reset must sign out every browser")
	}
	if _, err := s.SignIn(ctx, "abebe@example.com", "a brand new one"); err != nil {
		t.Errorf("the new password must work: %v", err)
	}

	// An expired link is worthless.
	_, late, err := s.StartReset(ctx, "abebe@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE password_resets SET expires_at = now() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResetPassword(ctx, late, "another one here"); !errors.Is(err, ErrBadReset) {
		t.Errorf("expired link: err = %v", err)
	}

	// Three so far today; the limit is five.
	for range 2 {
		if _, _, err := s.StartReset(ctx, "abebe@example.com"); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.StartReset(ctx, "abebe@example.com"); !errors.Is(err, ErrTooManyResets) {
		t.Errorf("sixth link: err = %v, want ErrTooManyResets", err)
	}
}
