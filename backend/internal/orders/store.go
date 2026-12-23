package orders

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"billevents/backend/internal/orders/gen"
)

const (
	HoldFor    = 30 * time.Minute // how long tickets stay reserved for an unpaid order
	MaxPerTier = 6                // business rule: at most 6 tickets of one type per order
)

var (
	ErrNotFound    = errors.New("order not found")
	ErrNotOnSale   = errors.New("this event is not on sale")
	ErrUnknownTier = errors.New("unknown ticket type")
	ErrBadQuantity = errors.New("invalid ticket quantity")
	ErrNotPayable  = errors.New("order can no longer be paid")
	ErrExpired     = errors.New("the hold on these tickets has run out")
)

// SoldOutError says WHICH ticket type ran out, so the buyer can pick another.
type SoldOutError struct{ Tier string }

func (e *SoldOutError) Error() string { return "not enough tickets left: " + e.Tier }

type Line struct {
	TierCode string
	Quantity int
}

// NewOrder is what a buyer asks for. Notice what is NOT here: prices. The server looks those up.
type NewOrder struct {
	UserID                    uuid.UUID
	EventSlug                 string
	Lines                     []Line
	Name, Email, Phone        string
	Key                       string // the idempotency key
}

// Detail is one order with everything a receipt or a ticket screen needs.
type Detail struct {
	Order   gen.Order
	Event   gen.GetOrderEventRow
	Items   []gen.ListOrderItemsRow
	Tickets []gen.ListOrderTicketsRow
}

type Store struct {
	q   *gen.Queries
	db  *pgxpool.Pool
	now func() time.Time
}

func NewStore(db *pgxpool.Pool) *Store {
	return &Store{q: gen.New(db), db: db, now: time.Now}
}

func isUnique(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

func (s *Store) detail(ctx context.Context, o gen.Order) (Detail, error) {
	ev, err := s.q.GetOrderEvent(ctx, o.EventID)
	if err != nil {
		return Detail{}, fmt.Errorf("order event: %w", err)
	}
	items, err := s.q.ListOrderItems(ctx, o.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("order items: %w", err)
	}
	tickets, err := s.q.ListOrderTickets(ctx, o.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("order tickets: %w", err)
	}
	return Detail{Order: o, Event: ev, Items: items, Tickets: tickets}, nil
}

// Create reserves the tickets and opens a pending order.
// The bool reports whether a NEW order was made (false = this key was seen before,
// and the earlier order is returned: repeating the request is harmless).
func (s *Store) Create(ctx context.Context, in NewOrder) (Detail, bool, error) {
	for attempt := 0; attempt < 3; attempt++ {
		order, created, err := s.create(ctx, in)
		switch {
		case isUnique(err, "orders_ref_key"):
			continue // that ref is taken (very rare): the transaction is gone, start a fresh one
		case isUnique(err, "orders_user_id_idempotency_key_key"):
			// A double-click: both requests passed the "seen this key?" check, and the
			// other one saved first. Its transaction won; ours rolled back, stock included.
			order, err = s.q.GetOrderByKey(ctx, gen.GetOrderByKeyParams{UserID: in.UserID, IdempotencyKey: in.Key})
			if err != nil {
				return Detail{}, false, fmt.Errorf("create order: reread: %w", err)
			}
			created = false
		case err != nil:
			return Detail{}, false, err
		}
		d, err := s.detail(ctx, order)
		return d, created, err
	}
	return Detail{}, false, errors.New("create order: could not make a unique ref")
}

type pick struct {
	tier gen.ListTiersForSaleRow
	qty  int32
}

func (s *Store) create(ctx context.Context, in NewOrder) (gen.Order, bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return gen.Order{}, false, fmt.Errorf("create order: begin: %w", err)
	}
	defer tx.Rollback(ctx) // any return before Commit gives the reserved stock back
	q := s.q.WithTx(tx)

	// Seen this key before? Then this is a retry: hand back the first answer.
	existing, err := q.GetOrderByKey(ctx, gen.GetOrderByKeyParams{UserID: in.UserID, IdempotencyKey: in.Key})
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return gen.Order{}, false, fmt.Errorf("create order: key lookup: %w", err)
	}

	ev, err := q.GetSellableEvent(ctx, in.EventSlug)
	if errors.Is(err, pgx.ErrNoRows) {
		return gen.Order{}, false, ErrNotOnSale
	}
	if err != nil {
		return gen.Order{}, false, fmt.Errorf("create order: event: %w", err)
	}
	tiers, err := q.ListTiersForSale(ctx, ev.ID)
	if err != nil {
		return gen.Order{}, false, fmt.Errorf("create order: tiers: %w", err)
	}
	byCode := map[string]gen.ListTiersForSaleRow{}
	for _, t := range tiers {
		byCode[t.Code] = t
	}

	// Check what was asked for, and price it from OUR data.
	var picks []pick
	seen := map[string]bool{}
	var subtotal, fee int64
	for _, l := range in.Lines {
		t, ok := byCode[l.TierCode]
		if !ok {
			return gen.Order{}, false, ErrUnknownTier
		}
		if l.Quantity < 1 || l.Quantity > MaxPerTier || seen[l.TierCode] {
			return gen.Order{}, false, ErrBadQuantity
		}
		seen[l.TierCode] = true
		picks = append(picks, pick{tier: t, qty: int32(l.Quantity)})
		subtotal += t.PriceSantim * int64(l.Quantity)
		fee += FeeFor(t.PriceSantim) * int64(l.Quantity)
	}
	if len(picks) == 0 {
		return gen.Order{}, false, ErrBadQuantity
	}

	// Always reserve in the same order (by tier id). Two buyers taking the same two
	// tiers then queue up instead of each holding one and waiting for the other (a deadlock).
	slices.SortFunc(picks, func(a, b pick) int { return bytes.Compare(a.tier.ID[:], b.tier.ID[:]) })
	for _, p := range picks {
		changed, err := q.ReserveTickets(ctx, gen.ReserveTicketsParams{ID: p.tier.ID, N: p.qty})
		if err != nil {
			return gen.Order{}, false, fmt.Errorf("create order: reserve: %w", err)
		}
		if changed == 0 {
			return gen.Order{}, false, &SoldOutError{Tier: p.tier.Name}
		}
	}

	order, err := q.CreateOrder(ctx, gen.CreateOrderParams{
		Ref: NewRef(), UserID: in.UserID, EventID: ev.ID,
		SubtotalSantim: subtotal, FeeSantim: fee, TotalSantim: subtotal + fee,
		ContactName: in.Name, ContactEmail: in.Email, ContactPhone: in.Phone,
		IdempotencyKey: in.Key, ExpiresAt: s.now().Add(HoldFor),
	})
	if err != nil {
		return gen.Order{}, false, fmt.Errorf("create order: %w", err)
	}
	for _, p := range picks {
		if err := q.CreateOrderItem(ctx, gen.CreateOrderItemParams{
			OrderID: order.ID, TierID: p.tier.ID, TierName: p.tier.Name,
			UnitPriceSantim: p.tier.PriceSantim, Quantity: p.qty,
		}); err != nil {
			return gen.Order{}, false, fmt.Errorf("create order: item: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return gen.Order{}, false, fmt.Errorf("create order: commit: %w", err)
	}
	return order, true, nil
}

// release gives an order's reserved tickets back to the event.
func release(ctx context.Context, q *gen.Queries, orderID uuid.UUID) error {
	items, err := q.ListOrderItems(ctx, orderID)
	if err != nil {
		return fmt.Errorf("release: items: %w", err)
	}
	for _, it := range items {
		if err := q.ReleaseTickets(ctx, gen.ReleaseTicketsParams{ID: it.TierID, N: it.Quantity}); err != nil {
			return fmt.Errorf("release: %w", err)
		}
	}
	return nil
}

// ConfirmPayment marks an order paid and issues its tickets, in one transaction.
// Today the simulated payment calls it; later, BillPay's confirmation will.
// Confirming an order that is already paid changes nothing and returns it: safe to repeat.
func (s *Store) ConfirmPayment(ctx context.Context, userID uuid.UUID, ref, method string) (Detail, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Detail{}, fmt.Errorf("confirm payment: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	order, err := q.GetOwnedOrderForUpdate(ctx, gen.GetOwnedOrderForUpdateParams{Ref: ref, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("confirm payment: lock: %w", err)
	}

	switch {
	case order.Status == "paid":
		return s.detail(ctx, order) // already done: the same answer again
	case order.Status != "pending":
		return Detail{}, ErrNotPayable
	case !order.ExpiresAt.After(s.now()):
		// Too late: the hold ran out. Give the stock back now rather than waiting for the sweeper.
		if err := release(ctx, q, order.ID); err != nil {
			return Detail{}, err
		}
		if _, err := q.SetOrderStatus(ctx, gen.SetOrderStatusParams{ID: order.ID, Status: "expired"}); err != nil {
			return Detail{}, fmt.Errorf("confirm payment: expire: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return Detail{}, fmt.Errorf("confirm payment: commit: %w", err)
		}
		return Detail{}, ErrExpired
	}

	paid, err := q.MarkOrderPaid(ctx, gen.MarkOrderPaidParams{ID: order.ID, PaymentMethod: &method})
	if err != nil {
		return Detail{}, fmt.Errorf("confirm payment: mark paid: %w", err)
	}
	items, err := q.ListOrderItems(ctx, order.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("confirm payment: items: %w", err)
	}
	for _, it := range items {
		for n := int32(0); n < it.Quantity; n++ { // one ticket per seat bought
			if err := q.CreateTicket(ctx, gen.CreateTicketParams{OrderID: order.ID, TierID: it.TierID, Code: NewTicketCode()}); err != nil {
				return Detail{}, fmt.Errorf("confirm payment: ticket: %w", err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Detail{}, fmt.Errorf("confirm payment: commit: %w", err)
	}
	return s.detail(ctx, paid)
}

// Cancel abandons an unpaid order and returns its tickets to sale.
func (s *Store) Cancel(ctx context.Context, userID uuid.UUID, ref string) (Detail, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Detail{}, fmt.Errorf("cancel order: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	order, err := q.GetOwnedOrderForUpdate(ctx, gen.GetOwnedOrderForUpdateParams{Ref: ref, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("cancel order: lock: %w", err)
	}
	if order.Status != "pending" {
		return Detail{}, ErrNotPayable
	}
	if err := release(ctx, q, order.ID); err != nil {
		return Detail{}, err
	}
	cancelled, err := q.SetOrderStatus(ctx, gen.SetOrderStatusParams{ID: order.ID, Status: "cancelled"})
	if err != nil {
		return Detail{}, fmt.Errorf("cancel order: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Detail{}, fmt.Errorf("cancel order: commit: %w", err)
	}
	return s.detail(ctx, cancelled)
}

// Get returns one of the account's own orders.
func (s *Store) Get(ctx context.Context, userID uuid.UUID, ref string) (Detail, error) {
	order, err := s.q.GetOwnedOrder(ctx, gen.GetOwnedOrderParams{Ref: ref, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, ErrNotFound // not there, or not yours: the same answer
	}
	if err != nil {
		return Detail{}, fmt.Errorf("get order: %w", err)
	}
	return s.detail(ctx, order)
}

// List returns the account's orders, newest first.
func (s *Store) List(ctx context.Context, userID uuid.UUID) ([]gen.ListOrdersForUserRow, error) {
	rows, err := s.q.ListOrdersForUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return rows, nil
}

// ExpireOverdue ends unpaid orders whose 30 minutes ran out and returns their tickets
// to sale. The background sweeper calls it every minute. It reports how many it ended.
func (s *Store) ExpireOverdue(ctx context.Context) (int, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("expire orders: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	ids, err := q.ListExpiredOrders(ctx)
	if err != nil {
		return 0, fmt.Errorf("expire orders: find: %w", err)
	}
	for _, id := range ids {
		if err := release(ctx, q, id); err != nil {
			return 0, err
		}
		if _, err := q.SetOrderStatus(ctx, gen.SetOrderStatusParams{ID: id, Status: "expired"}); err != nil {
			return 0, fmt.Errorf("expire orders: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("expire orders: commit: %w", err)
	}
	return len(ids), nil
}