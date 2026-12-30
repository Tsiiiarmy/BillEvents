package orders

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"billevents/backend/internal/database"
)

func testStore(t *testing.T) *Store {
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
	if _, err := pool.Exec(ctx, `TRUNCATE users, organizer_applications, events CASCADE`); err != nil {
		t.Fatalf("empty tables (did you run the migrations on the test database?): %v", err)
	}
	return NewStore(pool)
}

func buyer(t *testing.T, s *Store, n int) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := s.db.QueryRow(context.Background(),
		`INSERT INTO users (name, email, phone, password_hash) VALUES ('Buyer', $1, $2, 'x') RETURNING id`,
		fmt.Sprintf("buyer%d@example.com", n), fmt.Sprintf("+2519%08d", n)).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// concert makes a published event with one "regular" tier: 400 birr, `stock` tickets.
func concert(t *testing.T, s *Store, stock int) {
	t.Helper()
	_, err := s.db.Exec(context.Background(), `
		WITH e AS (
			INSERT INTO events (slug, title, category, venue, city, starts_at, status)
			VALUES ('concert', 'Concert', 'music', 'Hall', 'Addis Ababa', now() + interval '7 days', 'published')
			RETURNING id)
		INSERT INTO ticket_tiers (event_id, code, name, price_santim, quantity)
		SELECT id, 'regular', 'Regular', 40000, $1 FROM e`, stock)
	if err != nil {
		t.Fatal(err)
	}
}

func reserved(t *testing.T, s *Store) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(context.Background(), `SELECT reserved FROM ticket_tiers WHERE code = 'regular'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func want(user uuid.UUID, qty int, key string) NewOrder {
	return NewOrder{UserID: user, EventSlug: "concert", Lines: []Line{{TierCode: "regular", Quantity: qty}},
		Name: "Buyer", Email: "buyer@example.com", Phone: "+251911234567", Key: key}
}

// THE test: 20 people each want 1 ticket, at the same instant. Only 5 exist.
func TestNoOverselling(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	concert(t, s, 5)

	const buyers = 20
	users := make([]uuid.UUID, buyers)
	for i := range users {
		users[i] = buyer(t, s, i)
	}

	var wg sync.WaitGroup
	results := make(chan error, buyers)
	for i := range buyers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := s.Create(ctx, want(users[i], 1, fmt.Sprintf("key-%04d", i)))
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	got, soldOut := 0, 0
	for err := range results {
		var so *SoldOutError
		switch {
		case err == nil:
			got++
		case errors.As(err, &so):
			soldOut++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if got != 5 || soldOut != 15 {
		t.Errorf("%d bought, %d were told sold out: want 5 and 15", got, soldOut)
	}
	if n := reserved(t, s); n != 5 {
		t.Errorf("reserved = %d, want exactly 5", n)
	}
}

func TestSameKeyMeansSameOrder(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	concert(t, s, 10)
	u := buyer(t, s, 1)

	first, created, err := s.Create(ctx, want(u, 2, "checkout-abc-123"))
	if err != nil || !created {
		t.Fatalf("first: created=%v err=%v", created, err)
	}
	// 2 tickets at 400 birr; fee 5% = 20 birr each.
	if o := first.Order; o.SubtotalSantim != 80000 || o.FeeSantim != 4000 || o.TotalSantim != 84000 {
		t.Errorf("totals = %d + %d = %d, want 80000 + 4000 = 84000", o.SubtotalSantim, o.FeeSantim, o.TotalSantim)
	}

	// The network "retries" the same request five times at once.
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			again, created, err := s.Create(ctx, want(u, 2, "checkout-abc-123"))
			if err != nil || created || again.Order.Ref != first.Order.Ref {
				t.Errorf("retry: ref=%q created=%v err=%v, want the first order back", again.Order.Ref, created, err)
			}
		}()
	}
	wg.Wait()
	if n := reserved(t, s); n != 2 {
		t.Errorf("reserved = %d: a retry must not take tickets twice", n)
	}
}

func TestPayIssuesTicketsOnce(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	concert(t, s, 10)
	u, stranger := buyer(t, s, 1), buyer(t, s, 2)
	o, _, _ := s.Create(ctx, want(u, 3, "checkout-pay-001"))

	if _, err := s.ConfirmPayment(ctx, stranger, o.Order.Ref, "telebirr"); !errors.Is(err, ErrNotFound) {
		t.Errorf("paying someone else's order: err = %v, want ErrNotFound", err)
	}
	paid, err := s.ConfirmPayment(ctx, u, o.Order.Ref, "telebirr")
	if err != nil || paid.Order.Status != "paid" || len(paid.Tickets) != 3 {
		t.Fatalf("pay: status=%q tickets=%d err=%v", paid.Order.Status, len(paid.Tickets), err)
	}
	// A repeated confirmation must not print more tickets.
	again, err := s.ConfirmPayment(ctx, u, o.Order.Ref, "telebirr")
	if err != nil || len(again.Tickets) != 3 || again.Tickets[0].Code != paid.Tickets[0].Code {
		t.Errorf("paying twice: tickets=%d err=%v, want the same 3", len(again.Tickets), err)
	}
	if _, err := s.Cancel(ctx, u, o.Order.Ref); !errors.Is(err, ErrNotPayable) {
		t.Errorf("cancelling a paid order: err = %v, want ErrNotPayable", err)
	}
	if n := reserved(t, s); n != 3 {
		t.Errorf("reserved = %d, want 3 (sold)", n)
	}
}

func TestAbandonedOrdersGiveTheirTicketsBack(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	concert(t, s, 4)
	u := buyer(t, s, 1)

	// Cancelling returns stock at once.
	a, _, _ := s.Create(ctx, want(u, 2, "checkout-cancel"))
	if _, err := s.Cancel(ctx, u, a.Order.Ref); err != nil {
		t.Fatal(err)
	}
	if n := reserved(t, s); n != 0 {
		t.Fatalf("after cancel: reserved = %d, want 0", n)
	}

	// An order nobody pays: 31 minutes later the sweeper ends it.
	b, _, _ := s.Create(ctx, want(u, 4, "checkout-forgot"))
	if _, _, err := s.Create(ctx, want(u, 1, "checkout-late")); err == nil {
		t.Fatal("all 4 are held: a 5th must be refused")
	}
	s.now = func() time.Time { return time.Now().Add(31 * time.Minute) }
	if _, err := s.db.Exec(ctx, `UPDATE orders SET expires_at = now() - interval '1 minute' WHERE ref = $1`, b.Order.Ref); err != nil {
		t.Fatal(err)
	}
	if n, err := s.ExpireOverdue(ctx); err != nil || n != 1 {
		t.Fatalf("sweeper: ended %d orders, err %v, want 1", n, err)
	}
	if n := reserved(t, s); n != 0 {
		t.Errorf("after expiry: reserved = %d, want 0", n)
	}
	if _, err := s.ConfirmPayment(ctx, u, b.Order.Ref, "card"); !errors.Is(err, ErrNotPayable) {
		t.Errorf("paying an expired order: err = %v, want ErrNotPayable", err)
	}
}

func TestOrderRules(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	concert(t, s, 10)
	u := buyer(t, s, 1)

	seven := want(u, 7, "checkout-rule-1")
	if _, _, err := s.Create(ctx, seven); !errors.Is(err, ErrBadQuantity) {
		t.Errorf("7 of one type: err = %v, want ErrBadQuantity", err)
	}
	ghost := want(u, 1, "checkout-rule-2")
	ghost.Lines[0].TierCode = "backstage"
	if _, _, err := s.Create(ctx, ghost); !errors.Is(err, ErrUnknownTier) {
		t.Errorf("a made-up ticket type: err = %v, want ErrUnknownTier", err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE events SET status = 'approved' WHERE slug = 'concert'`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Create(ctx, want(u, 1, "checkout-rule-3")); !errors.Is(err, ErrNotOnSale) {
		t.Errorf("an unpublished event: err = %v, want ErrNotOnSale", err)
	}
	if n := reserved(t, s); n != 0 {
		t.Errorf("reserved = %d: a refused order must hold nothing", n)
	}
	// Even a direct write can't oversell: the table refuses.
	if _, err := s.db.Exec(ctx, `UPDATE ticket_tiers SET reserved = quantity + 1`); err == nil {
		t.Error("the database accepted reserved > quantity")
	}
}

func TestFee(t *testing.T) {
	for price, want := range map[int64]int64{
		0:       0,     // free tickets: no fee
		10000:   1000,  // 100 birr → 5 birr, raised to the 10 birr minimum
		40000:   2000,  // 400 birr → 20 birr
		1000000: 15000, // 10,000 birr → 500 birr, capped at 150
	} {
		if got := FeeFor(price); got != want {
			t.Errorf("FeeFor(%d) = %d, want %d", price, got, want)
		}
	}
}
