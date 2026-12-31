package notify

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"billevents/backend/internal/database"
)

type fakeSender struct {
	err  error
	sent int
}

func (f *fakeSender) Send(context.Context, string, string, string) error {
	f.sent++
	return f.err
}

func TestQueue(t *testing.T) {
	_ = godotenv.Load("../../.env")
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("refusing to run: not a test database")
	}
	ctx := context.Background()
	db, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	cases := []struct {
		name, wantStatus string
		err              error
	}{
		{"sent", "sent", nil},
		{"provider down: try again later", "waiting", errors.New("down")},
		{"impossible number: give up at once", "failed", ErrBadNumber},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := db.Exec(ctx, `TRUNCATE outbox`); err != nil {
				t.Fatalf("empty outbox (did you run the migration on the test database?): %v", err)
			}
			s := &fakeSender{err: tc.err}
			q := NewQueue(db, s, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
			for range 2 { // the same news twice is one message
				if err := q.Add(ctx, Message{Channel: "email", To: "a@example.com", Body: "secret link", Kind: "test", Key: "k1"}); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 { // the second step must find nothing due
				if _, err := q.step(ctx); err != nil {
					t.Fatal(err)
				}
			}
			var status string
			var body *string
			if err := db.QueryRow(ctx, `SELECT status, body FROM outbox`).Scan(&status, &body); err != nil {
				t.Fatal(err)
			}
			if status != tc.wantStatus || s.sent != 1 {
				t.Errorf("status = %q, sent %d times; want %q and once", status, s.sent, tc.wantStatus)
			}
			if erased := body == nil; erased != (status != "waiting") {
				t.Errorf("text erased = %v while status is %q", erased, status)
			}
		})
	}
}
