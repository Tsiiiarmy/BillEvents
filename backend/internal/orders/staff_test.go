package orders

import (
	"context"
	"errors"
	"testing"
)

func TestStaffSeesOrders(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	concert(t, s, 50)
	u := buyer(t, s, 1)

	// Three orders: two paid, one still held.
	var refs []string
	for i, key := range []string{"staff-view-001", "staff-view-002", "staff-view-003"} {
		o, _, err := s.Create(ctx, want(u, i+1, key))
		if err != nil {
			t.Fatal(err)
		}
		refs = append(refs, o.Order.Ref)
	}
	first, err := s.ConfirmPayment(ctx, u, refs[0], "telebirr")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmPayment(ctx, u, refs[1], "card"); err != nil {
		t.Fatal(err)
	}

	count := func(f StaffFilter) int {
		t.Helper()
		f.Limit = 10
		rows, err := s.StaffList(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	if n := count(StaffFilter{}); n != 3 {
		t.Errorf("all orders: %d, want 3", n)
	}
	if n := count(StaffFilter{Status: "paid"}); n != 2 {
		t.Errorf("paid: %d, want 2", n)
	}
	if n := count(StaffFilter{Query: refs[2]}); n != 1 {
		t.Errorf("search by order ref: %d, want 1", n)
	}
	if n := count(StaffFilter{Query: first.Tickets[0].Code}); n != 1 {
		t.Errorf("search by ticket code: %d, want 1", n)
	}
	if n := count(StaffFilter{Query: "BUYER@EXAMPLE"}); n != 3 {
		t.Errorf("search by email, any case: %d, want 3", n)
	}
	if n := count(StaffFilter{Query: "%"}); n != 0 {
		t.Errorf("a bare %% must be searched for literally, found %d", n)
	}
	if n := count(StaffFilter{Query: "'; DROP TABLE orders; --"}); n != 0 {
		t.Errorf("an injection attempt found %d orders", n)
	}

	// Pages: 2 per page gives 2 + 1, with nothing repeated or skipped.
	page1, _ := s.StaffList(ctx, StaffFilter{Limit: 2})
	if len(page1) != 3 { // Limit+1: the extra row says "there is more"
		t.Fatalf("page 1 returned %d rows, want 3", len(page1))
	}
	last := page1[1]
	page2, _ := s.StaffList(ctx, StaffFilter{Limit: 2, After: &Bookmark{At: last.CreatedAt, ID: last.ID}})
	if len(page2) != 1 || page2[0].Ref == page1[0].Ref || page2[0].Ref == page1[1].Ref {
		t.Errorf("page 2 = %d rows, want the 1 remaining order", len(page2))
	}

	// 1 + 2 tickets were issued; the held order has none yet.
	st, err := s.StaffStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 400 birr tickets with a 20 birr fee: (1 + 2) × 420 birr.
	if st.PaidOrders != 2 || st.OpenHolds != 1 || st.TicketsIssued != 3 || st.PaidSantim != 126000 || st.FeeSantim != 6000 {
		t.Errorf("stats = %+v", st)
	}

	// One order in full, including what happened at the door.
	door := buyer(t, s, 2)
	if _, err := s.checkIn(ctx, first.Order.EventID, door, first.Tickets[0].Code); err != nil {
		t.Fatal(err)
	}
	d, err := s.StaffGet(ctx, refs[0])
	if err != nil || d.AccountEmail != "buyer1@example.com" || len(d.Tickets) != 1 || len(d.Scans) != 1 || d.Scans[0].Result != Admitted {
		t.Errorf("detail: account=%q tickets=%d scans=%d err=%v", d.AccountEmail, len(d.Tickets), len(d.Scans), err)
	}
	if _, err := s.StaffGet(ctx, "BE-222222"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown ref: err = %v, want ErrNotFound", err)
	}
}
