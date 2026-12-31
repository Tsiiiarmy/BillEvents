package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"billevents/backend/internal/accounts"
	"billevents/backend/internal/notify"
)

type fakeQueue struct{ got chan notify.Message }

func (f fakeQueue) Has(string) bool { return true }
func (f fakeQueue) Add(_ context.Context, m notify.Message) error {
	f.got <- m
	return nil
}

type fakeResets struct{}

func (fakeResets) StartReset(_ context.Context, id string) (accounts.User, string, error) {
	if id == abebe.Email || id == abebe.Phone {
		return abebe, "tok-1", nil
	}
	return accounts.User{}, "", accounts.ErrNoSuchUser
}
func (fakeResets) ResetPassword(_ context.Context, token, _ string) (accounts.User, error) {
	if token == "tok-1" {
		return abebe, nil
	}
	return accounts.User{}, accounts.ErrBadReset
}

func resetDeps() (Deps, chan notify.Message) {
	got := make(chan notify.Message, 10)
	d := authDeps(&fakeAccounts{})
	d.Resets = fakeResets{}
	d.Messages = &Messenger{Queue: fakeQueue{got}, SiteURL: "http://site", Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return d, got
}

func TestForgotPasswordNeverTellsWhoHasAnAccount(t *testing.T) {
	d, got := resetDeps()
	answers := map[string]bool{}
	for _, id := range []string{"nobody@example.com", "Abebe@example.com", "0911 234 567"} {
		rec := serve(t, d, authPost(t, "/auth/forgot", map[string]string{"id": id}))
		if rec.Code != http.StatusAccepted {
			t.Fatalf("%s: status = %d (body %s)", id, rec.Code, rec.Body)
		}
		answers[rec.Body.String()] = true
	}
	if len(answers) != 1 {
		t.Errorf("answers differ: %v", answers)
	}
	channels := map[string]bool{}
	for range 2 { // two messages, for the two real requests
		select {
		case m := <-got:
			channels[m.Channel] = true
			if !strings.Contains(m.Body, "http://site/reset#tok-1") {
				t.Errorf("no link in %q", m.Body)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no message was queued")
		}
	}
	if !channels["email"] || !channels["sms"] {
		t.Errorf("channels = %v, want email and sms", channels)
	}
}

func TestResetPassword(t *testing.T) {
	cases := []struct {
		name, token, password string
		want                  int
	}{
		{"works", "tok-1", "a brand new one", http.StatusNoContent},
		{"bad link", "nonsense", "a brand new one", http.StatusGone},
		{"short password", "tok-1", "short", http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, got := resetDeps()
			rec := serve(t, d, authPost(t, "/auth/reset", map[string]string{"token": tc.token, "password": tc.password}))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
			if warned := len(got) == 1; warned != (tc.want == http.StatusNoContent) {
				t.Errorf("owner warned = %v", warned)
			}
		})
	}
}
