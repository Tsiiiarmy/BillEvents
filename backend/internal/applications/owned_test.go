package applications

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// newUser inserts a bare account to own applications.
func newUser(t *testing.T, s *Store, email, phone string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := s.db.QueryRow(context.Background(),
		`INSERT INTO users (name, email, phone, password_hash) VALUES ('Test User', $1, $2, 'x') RETURNING id`,
		email, phone).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOneApplicationPerAccountAndResubmitInPlace(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	sara := newUser(t, s, "sara@example.com", "+251911111111")
	meron := newUser(t, s, "meron@example.com", "+251922222222")

	if _, err := s.LatestFor(ctx, sara); !errors.Is(err, ErrNotFound) {
		t.Fatalf("before applying: err = %v, want ErrNotFound", err)
	}

	app, err := s.CreateFor(ctx, sara, sample())
	if err != nil || app.Status != "pending" {
		t.Fatalf("CreateFor: status=%q err=%v", app.Status, err)
	}
	if _, err := s.CreateFor(ctx, sara, sample()); !errors.Is(err, ErrAlreadyApplied) {
		t.Errorf("a second application: err = %v, want ErrAlreadyApplied", err)
	}
	if got, err := s.LatestFor(ctx, sara); err != nil || got.Ref != app.Ref {
		t.Errorf("LatestFor: ref=%q err=%v", got.Ref, err)
	}
	if _, err := s.LatestFor(ctx, meron); !errors.Is(err, ErrNotFound) {
		t.Error("one account must never see another account's application")
	}

	// Not waiting for changes yet: nothing to resubmit.
	if _, err := s.Resubmit(ctx, sara, sample(), "Sara (applicant)"); !errors.Is(err, ErrNotResubmittable) {
		t.Errorf("resubmitting a pending application: err = %v, want ErrNotResubmittable", err)
	}

	// Staff ask for changes; Sara fixes her city and resubmits THE SAME application.
	if _, err := s.Decide(ctx, app.Ref, "changes_required", ptr("Wrong city"), "Hana"); err != nil {
		t.Fatal(err)
	}
	fixed := sample()
	fixed.City = "Hawassa"
	again, err := s.Resubmit(ctx, sara, fixed, "Sara (applicant)")
	if err != nil {
		t.Fatalf("Resubmit: %v", err)
	}
	if again.Ref != app.Ref || again.Status != "pending" || again.City != "Hawassa" || again.ReviewNote != nil {
		t.Errorf("after resubmit: ref=%q status=%q city=%q note=%v", again.Ref, again.Status, again.City, again.ReviewNote)
	}
	if n := auditCount(t, s, app.ID); n != 2 {
		t.Errorf("audit lines = %d, want 2 (changes requested, then resubmitted)", n)
	}

	// Documents: only the owner, and only while it is open.
	doc := NewDocument{DocType: "bank", FileName: "bank.pdf", ContentType: "application/pdf", SizeBytes: 1000, StorageKey: "k-owned-1"}
	if _, _, err := s.AddDocumentFor(ctx, meron, app.Ref, doc); !errors.Is(err, ErrNotFound) {
		t.Errorf("someone else's application: err = %v, want ErrNotFound", err)
	}
	if _, _, err := s.AddDocumentFor(ctx, sara, app.Ref, doc); err != nil {
		t.Fatalf("AddDocumentFor: %v", err)
	}
	doc.StorageKey = "k-owned-2"
	if _, replaced, err := s.AddDocumentFor(ctx, sara, app.Ref, doc); err != nil || replaced != "k-owned-1" {
		t.Errorf("replacing: replaced=%q err=%v, want the old file's key", replaced, err)
	}

	// A rejection closes it; then, and only then, a fresh application is allowed.
	if _, err := s.Decide(ctx, app.Ref, "rejected", ptr("Not eligible"), "Hana"); err != nil {
		t.Fatal(err)
	}
	doc.StorageKey = "k-owned-3"
	if _, _, err := s.AddDocumentFor(ctx, sara, app.Ref, doc); !errors.Is(err, ErrClosed) {
		t.Errorf("uploading to a rejected application: err = %v, want ErrClosed", err)
	}
	second, err := s.CreateFor(ctx, sara, sample())
	if err != nil || second.Ref == app.Ref {
		t.Errorf("applying again after a rejection: ref=%q err=%v", second.Ref, err)
	}
}
