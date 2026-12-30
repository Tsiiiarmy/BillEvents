package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"billevents/backend/internal/orders"
	ordgen "billevents/backend/internal/orders/gen"
)

type fakeStaffOrders struct{ got orders.StaffFilter }

func (f *fakeStaffOrders) StaffList(_ context.Context, filter orders.StaffFilter) ([]ordgen.StaffListOrdersRow, error) {
	f.got = filter
	rows := make([]ordgen.StaffListOrdersRow, filter.Limit+1) // always "one more page"
	for i := range rows {
		rows[i] = ordgen.StaffListOrdersRow{ID: uuid.New(), Ref: "BE-TEST22", Status: "paid", CreatedAt: time.Now()}
	}
	return rows, nil
}
func (f *fakeStaffOrders) StaffStats(context.Context) (ordgen.StaffOrderStatsRow, error) {
	return ordgen.StaffOrderStatsRow{PaidOrders: 2}, nil
}
func (f *fakeStaffOrders) StaffGet(_ context.Context, ref string) (orders.StaffDetail, error) {
	if ref != "BE-TEST22" {
		return orders.StaffDetail{}, orders.ErrNotFound
	}
	return orders.StaffDetail{
		Detail: orders.Detail{
			Order:   ordgen.Order{Ref: ref, Status: "paid", ContactEmail: "abebe@example.com"},
			Tickets: []ordgen.ListOrderTicketsRow{{Code: "4JTN-9QKD-2MR7", Status: "valid", TierName: "Regular"}},
		},
	}, nil
}

func (f *fakeStaffOrders) StaffGateEvents(context.Context) ([]ordgen.StaffGateEventsRow, error) {
	return []ordgen.StaffGateEventsRow{{Slug: "concert", Title: "Concert", Issued: 3, CheckedIn: 1}}, nil // never scanned: LastScanAt is zero
}
func (f *fakeStaffOrders) StaffRecentScans(context.Context) ([]ordgen.StaffRecentScansRow, error) {
	return []ordgen.StaffRecentScansRow{{Result: "admitted", Code: "4JTN-9QKD-2MR7", ScannedBy: "Door"}}, nil
}
func (f *fakeStaffOrders) StaffOrganizers(context.Context) ([]ordgen.StaffOrganizersRow, error) {
	return []ordgen.StaffOrganizersRow{{Ref: "APP-TEST22", FullName: "Abebe Kebede"}}, nil
}

func staffOrderDeps(f *fakeStaffOrders) Deps {
	d := devDeps(&fakeStore{})
	d.Accounts = &staffAccounts{}
	d.StaffOrders = f
	return d
}

func TestStaffOrdersAreForTheRightRoles(t *testing.T) {
	cases := []struct {
		name, path, ticket string
		want               int
	}{
		{"no session", "/staff/orders", "", http.StatusUnauthorized},
		{"a customer", "/staff/orders", "customer-ticket", http.StatusForbidden},
		{"compliance has no business with orders", "/staff/orders", "compliance-ticket", http.StatusForbidden},
		{"an auditor may read", "/staff/orders", "auditor-ticket", http.StatusOK},
		{"the owner may read", "/staff/order-stats", "owner-ticket", http.StatusOK},
		{"one order", "/staff/orders/BE-TEST22", "auditor-ticket", http.StatusOK},
		{"lower case ref", "/staff/orders/be-test22", "auditor-ticket", http.StatusOK},
		{"no such order", "/staff/orders/BE-999999", "auditor-ticket", http.StatusNotFound},
		{"not a ref", "/staff/orders/1%20OR%201=1", "auditor-ticket", http.StatusNotFound},
		{"an unknown status", "/staff/orders?status=refunded", "auditor-ticket", http.StatusBadRequest},
		{"a broken bookmark", "/staff/orders?cursor=not-a-bookmark", "auditor-ticket", http.StatusBadRequest},
		{"too many at once", "/staff/orders?limit=5000", "auditor-ticket", http.StatusBadRequest},
		{"the doors, for an auditor", "/staff/gate", "auditor-ticket", http.StatusOK},
		{"recent scans", "/staff/gate/scans", "auditor-ticket", http.StatusOK},
		{"the doors are not compliance's business", "/staff/gate", "compliance-ticket", http.StatusForbidden},
		{"organizers, for compliance", "/staff/organizers", "compliance-ticket", http.StatusOK},
		{"organizers are not for customers", "/staff/organizers", "customer-ticket", http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, staffOrderDeps(&fakeStaffOrders{}), jsonReq(t, http.MethodGet, tc.path, tc.ticket, nil))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

func TestStaffNeverSeeAUsableTicket(t *testing.T) {
	rec := serve(t, staffOrderDeps(&fakeStaffOrders{}), jsonReq(t, http.MethodGet, "/staff/orders/BE-TEST22", "owner-ticket", nil))
	body := rec.Body.String()
	if strings.Contains(body, "4JTN-9QKD") || strings.Contains(body, "BE1.") {
		t.Errorf("the response carries a usable ticket: %s", body)
	}
	if !strings.Contains(body, "2MR7") {
		t.Errorf("the last block should be shown so staff can tell tickets apart: %s", body)
	}
	if rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", rec.Header().Get("Cache-Control"))
	}
}

func TestStaffOrderPaging(t *testing.T) {
	f := &fakeStaffOrders{}
	rec := serve(t, staffOrderDeps(f), jsonReq(t, http.MethodGet, "/staff/orders?status=paid&q=abebe&limit=2", "auditor-ticket", nil))
	var page struct {
		Items      []map[string]any `json:"items"`
		NextCursor string           `json:"nextCursor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("response is not the JSON we expect: %v (body %s)", err, rec.Body)
	}
	if len(page.Items) != 2 || page.NextCursor == "" {
		t.Fatalf("items=%d next=%q, want 2 and a bookmark", len(page.Items), page.NextCursor)
	}
	if f.got.Status != "paid" || f.got.Query != "abebe" {
		t.Errorf("filter = %+v", f.got)
	}
	// The bookmark we handed out must be accepted back.
	rec = serve(t, staffOrderDeps(f), jsonReq(t, http.MethodGet, "/staff/orders?cursor="+page.NextCursor, "auditor-ticket", nil))
	if rec.Code != http.StatusOK || f.got.After == nil {
		t.Errorf("following the bookmark: status %d, after=%v", rec.Code, f.got.After)
	}
}
