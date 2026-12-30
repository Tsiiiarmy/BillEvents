package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"billevents/backend/internal/orders"
	ordgen "billevents/backend/internal/orders/gen"
)

type fakeOrders struct {
	err     error
	got     *orders.NewOrder // nil = Create was never called
	created bool
}

func (f *fakeOrders) Create(_ context.Context, in orders.NewOrder) (orders.Detail, bool, error) {
	if f.err != nil {
		return orders.Detail{}, false, f.err
	}
	f.got = &in
	return orders.Detail{Order: ordgen.Order{Ref: "BE-TEST22", Status: "pending", ExpiresAt: time.Now().Add(30 * time.Minute)}}, f.created, nil
}
func (f *fakeOrders) ConfirmPayment(context.Context, uuid.UUID, string, string) (orders.Detail, error) {
	return orders.Detail{Order: ordgen.Order{Ref: "BE-TEST22", Status: "paid"}}, nil
}
func (f *fakeOrders) Cancel(context.Context, uuid.UUID, string) (orders.Detail, error) {
	return orders.Detail{}, orders.ErrNotPayable
}
func (f *fakeOrders) Get(context.Context, uuid.UUID, string) (orders.Detail, error) {
	return orders.Detail{}, orders.ErrNotFound
}
func (f *fakeOrders) List(context.Context, uuid.UUID) ([]ordgen.ListOrdersForUserRow, error) {
	return []ordgen.ListOrdersForUserRow{}, nil
}

func orderDeps(f *fakeOrders) Deps {
	d := devDeps(&fakeStore{})
	d.Accounts = &staffAccounts{}
	d.Orders = f
	d.AllowMockPayment = true
	return d
}

func goodOrder() map[string]any {
	return map[string]any{
		"eventId": "addis-jazz-night",
		"items":   []map[string]any{{"tierId": "regular", "quantity": 2}},
		"contact": map[string]string{"name": "Abebe Kebede", "email": "Abebe@Example.com", "phone": "0911 234 567"},
	}
}

func TestCreateOrder(t *testing.T) {
	smuggled := goodOrder()
	smuggled["totalSantim"] = 1 // trying to name your own price

	tooMany := goodOrder()
	tooMany["items"] = []map[string]any{{"tierId": "regular", "quantity": 7}}

	cases := []struct {
		name, ticket, key string
		body              map[string]any
		storeErr          error
		firstTime         bool
		want              int
	}{
		{"a new order", "customer-ticket", "checkout-key-0001", goodOrder(), nil, true, http.StatusCreated},
		{"the same request again", "customer-ticket", "checkout-key-0001", goodOrder(), nil, false, http.StatusOK},
		{"not signed in", "", "checkout-key-0001", goodOrder(), nil, true, http.StatusUnauthorized},
		{"no idempotency key", "customer-ticket", "", goodOrder(), nil, true, http.StatusBadRequest},
		{"a price sent by the browser", "customer-ticket", "checkout-key-0001", smuggled, nil, true, http.StatusBadRequest},
		{"seven of one type", "customer-ticket", "checkout-key-0001", tooMany, nil, true, http.StatusUnprocessableEntity},
		{"sold out", "customer-ticket", "checkout-key-0001", goodOrder(), &orders.SoldOutError{Tier: "Regular"}, true, http.StatusConflict},
		{"not on sale", "customer-ticket", "checkout-key-0001", goodOrder(), orders.ErrNotOnSale, true, http.StatusConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeOrders{err: tc.storeErr, created: tc.firstTime}
			req := jsonReq(t, http.MethodPost, "/orders", tc.ticket, tc.body)
			if tc.key != "" {
				req.Header.Set("Idempotency-Key", tc.key)
			}
			rec := serve(t, orderDeps(f), req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
			if f.got != nil {
				if f.got.UserID != abebe.ID || f.got.Key != tc.key {
					t.Errorf("order = %+v: must carry the signed-in account and the key", f.got)
				}
				if f.got.Email != "abebe@example.com" || f.got.Phone != "+251911234567" {
					t.Errorf("contact not normalised: %q %q", f.got.Email, f.got.Phone)
				}
			}
		})
	}
}

func TestPaymentIsSimulatedOnlyOnALaptop(t *testing.T) {
	for _, production := range []bool{false, true} {
		deps := orderDeps(&fakeOrders{})
		deps.AllowMockPayment = !production
		rec := serve(t, deps, jsonReq(t, http.MethodPost, "/orders/BE-TEST22/pay", "customer-ticket", map[string]string{"method": "telebirr"}))
		want := http.StatusOK
		if production {
			want = http.StatusNotImplemented
		}
		if rec.Code != want {
			t.Errorf("production=%v: status = %d, want %d", production, rec.Code, want)
		}
	}
}

func TestOrdersBelongToTheirAccount(t *testing.T) {
	cases := []struct {
		name, method, path, ticket string
		want                       int
	}{
		{"my orders need a session", http.MethodGet, "/orders", "", http.StatusUnauthorized},
		{"my orders", http.MethodGet, "/orders", "customer-ticket", http.StatusOK},
		{"someone else's order looks like no order", http.MethodGet, "/orders/BE-TEST22", "customer-ticket", http.StatusNotFound},
		{"not even a ref", http.MethodGet, "/orders/'%20OR%20'1'='1", "customer-ticket", http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, orderDeps(&fakeOrders{}), jsonReq(t, tc.method, tc.path, tc.ticket, nil))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}
