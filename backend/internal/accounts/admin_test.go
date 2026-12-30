package accounts

import (
	"context"
	"testing"
	"time"
)

func TestSignInsAreRecordedAndListed(t *testing.T) {
	s := testService(t)
	ctx := context.Background()

	abebe, _ := s.SignUp(ctx, "Abebe Kebede", "abebe@example.com", "+251911234567", pw)
	sara, _ := s.SignUp(ctx, "Sara Tesfaye", "sara@example.com", "+251922333444", pw)

	// Abebe signs in twice; Sara has an account but never signs in.
	for range 2 {
		if _, _, err := s.StartSession(ctx, abebe.ID, time.Hour); err != nil {
			t.Fatalf("StartSession: %v", err)
		}
	}

	stats, err := s.UserStats(ctx)
	if err != nil {
		t.Fatalf("UserStats: %v", err)
	}
	if stats.TotalUsers != 2 || stats.NewThisWeek != 2 || stats.SignedInToday != 1 || stats.WithLiveSession != 1 {
		t.Errorf("stats = %+v, want 2 users, 2 new, 1 signed in today, 1 with a live session", stats)
	}

	signIns, next, err := s.ListSignIns(ctx, 0, 50)
	if err != nil || len(signIns) != 2 || next != 0 || signIns[0].UserID != abebe.ID {
		t.Errorf("sign-ins = %d rows, next %d, err %v: want Abebe's 2", len(signIns), next, err)
	}

	users, _, err := s.ListUsers(ctx, "", nil, 20)
	if err != nil || len(users) != 2 {
		t.Fatalf("ListUsers: %d rows, err %v", len(users), err)
	}
	for _, u := range users {
		switch u.ID {
		case abebe.ID:
			if u.LastSignInAt == nil || u.LiveSessions != 2 {
				t.Errorf("Abebe: last sign-in %v, live sessions %d, want a time and 2", u.LastSignInAt, u.LiveSessions)
			}
		case sara.ID:
			if u.LastSignInAt != nil || u.LiveSessions != 0 {
				t.Errorf("Sara never signed in, but shows %v and %d", u.LastSignInAt, u.LiveSessions)
			}
		}
	}

	// Search finds by name, email or phone, ignoring case.
	for _, q := range []string{"SARA", "sara@", "0922"} {
		if _, _, err := s.ListUsers(ctx, q, nil, 20); err != nil {
			t.Fatalf("search %q: %v", q, err)
		}
	}
	found, _, _ := s.ListUsers(ctx, "sara", nil, 20)
	if len(found) != 1 || found[0].ID != sara.ID {
		t.Errorf("search \"sara\" found %d accounts", len(found))
	}

	// Paging: one per page must walk through both without repeating.
	first, cursor, _ := s.ListUsers(ctx, "", nil, 1)
	if len(first) != 1 || cursor == nil {
		t.Fatalf("page 1: %d rows, cursor %v", len(first), cursor)
	}
	second, end, _ := s.ListUsers(ctx, "", cursor, 1)
	if len(second) != 1 || end != nil || second[0].ID == first[0].ID {
		t.Errorf("page 2: %d rows, cursor %v, same account twice = %v", len(second), end, len(second) == 1 && second[0].ID == first[0].ID)
	}
}
