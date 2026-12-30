package orders

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// paidTickets buys `n` tickets for the concert and returns the event's id and the ticket codes.
func paidTickets(t *testing.T, s *Store, n int) (uuid.UUID, []string) {
	t.Helper()
	ctx := context.Background()
	concert(t, s, 10)
	u := buyer(t, s, 1)
	o, _, err := s.Create(ctx, want(u, n, "checkout-gate-001"))
	if err != nil {
		t.Fatal(err)
	}
	paid, err := s.ConfirmPayment(ctx, u, o.Order.Ref, "telebirr")
	if err != nil {
		t.Fatal(err)
	}
	codes := make([]string, len(paid.Tickets))
	for i, tk := range paid.Tickets {
		codes[i] = tk.Code
	}
	return paid.Order.EventID, codes
}

// THE test: twenty scanners read the same ticket in the same instant.
func TestOneTicketAdmitsOnePerson(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	event, codes := paidTickets(t, s, 1)
	door := buyer(t, s, 2) // the account doing the scanning

	const scanners = 20
	var wg sync.WaitGroup
	outcomes := make(chan string, scanners)
	for range scanners {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := s.checkIn(ctx, event, door, codes[0])
			if err != nil {
				t.Errorf("scan: %v", err)
			}
			outcomes <- res.Outcome
		}()
	}
	wg.Wait()
	close(outcomes)

	count := map[string]int{}
	for o := range outcomes {
		count[o]++
	}
	if count[Admitted] != 1 || count[AlreadyUsed] != scanners-1 {
		t.Errorf("outcomes = %v, want exactly 1 admitted and %d already_used", count, scanners-1)
	}

	// The logbook has every one of them, and cannot be rewritten.
	var lines int
	_ = s.db.QueryRow(ctx, `SELECT count(*) FROM ticket_scans`).Scan(&lines)
	if lines != scanners {
		t.Errorf("logbook has %d lines, want %d", lines, scanners)
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM ticket_scans`); err == nil {
		t.Error("the logbook let a line be deleted")
	}
}

func TestGateAnswers(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	event, codes := paidTickets(t, s, 2)
	door := buyer(t, s, 2)

	check := func(name string, eventID uuid.UUID, code, wantOutcome string) {
		t.Helper()
		res, err := s.checkIn(ctx, eventID, door, code)
		if err != nil || res.Outcome != wantOutcome {
			t.Errorf("%s: outcome=%q err=%v, want %q", name, res.Outcome, err, wantOutcome)
		}
		if wantOutcome == WrongEvent && (res.Holder != "" || res.OrderRef != "") {
			t.Errorf("%s: leaked details of another event's ticket: %+v", name, res)
		}
	}

	check("a ticket nobody sold", event, "2222-2222-2222", Unknown)
	check("a real ticket at the wrong door", uuid.New(), codes[0], WrongEvent)
	check("first scan", event, codes[0], Admitted)
	check("second scan", event, codes[0], AlreadyUsed)
	check("the other ticket is untouched", event, codes[1], Admitted)

	if _, err := s.db.Exec(ctx, `UPDATE tickets SET status = 'void' WHERE code = $1`, codes[1]); err != nil {
		t.Fatal(err)
	}
	check("a voided ticket", event, codes[1], Void)
}
