package applications

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"billevents/backend/internal/applications/gen"
	"billevents/backend/internal/database"
)

// testStore connects to the TEST database and empties it before each test.
func testStore(t *testing.T) *Store {
	t.Helper()
	_ = godotenv.Load("../../.env") // tests run in this folder; .env is two folders up

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}

	// Safety guard: these tests DELETE data, so only ever on a database named *_test.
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

		if _, err := pool.Exec(ctx, `TRUNCATE event_owners, application_reviews, application_documents, organizer_applications`); err != nil {
		t.Fatalf("empty tables (did you run the migrations on the test database?): %v", err)
	}
	return NewStore(pool)
}

// ptr turns a value into a pointer: ptr("x") gives a *string. [T any] = any type.
func ptr[T any](v T) *T { return &v }

func sample() gen.CreateApplicationParams {
	now := time.Now().UTC()
	return gen.CreateApplicationParams{
		EventKinds:       []string{"Festivals", "Concerts & music"},
		EventSize:        "medium",
		Email:            "abebe@example.com",
		FaydaSub:         "demo-sub-1",
		FullName:         "Abebe Kebede",
		Phone:            "+251911234567",
		DateOfBirth:      ptr(time.Date(1995, 3, 14, 0, 0, 0, 0, time.UTC)),
		IDLast4:          "9012",
		FaydaVerifiedAt:  now,
		OrganizerType:    "company",
		OrgName:          ptr("Addis Events PLC"),
		City:             "Addis Ababa",
		Answers:          []byte(`{"headId": false}`),
		AgreedAccurateAt: now,
	}
}

func TestCreateAndGetByRef(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	created, err := s.Create(ctx, sample())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID == uuid.Nil || !refPattern.MatchString(created.Ref) {
		t.Fatalf("missing id or bad ref: %v %q", created.ID, created.Ref)
	}
	if created.Status != "pending" {
		t.Errorf("status = %q, want pending", created.Status)
	}

	got, err := s.GetByRef(ctx, created.Ref)
	if err != nil {
		t.Fatalf("GetByRef: %v", err)
	}
	if got.ID != created.ID || got.FullName != "Abebe Kebede" {
		t.Errorf("read back a different application: %+v", got)
	}
	if !slices.Equal(got.EventKinds, []string{"Festivals", "Concerts & music"}) {
		t.Errorf("EventKinds = %v", got.EventKinds)
	}
	if got.OrgName == nil || *got.OrgName != "Addis Events PLC" {
		t.Errorf("OrgName = %v", got.OrgName)
	}
	if got.OtherKind != nil {
		t.Errorf("OtherKind should be nil, got %q", *got.OtherKind)
	}
	if got.DateOfBirth == nil || got.DateOfBirth.Format("2006-01-02") != "1995-03-14" {
		t.Errorf("DateOfBirth = %v", got.DateOfBirth)
	}

	var answers map[string]bool
	if err := json.Unmarshal(got.Answers, &answers); err != nil {
		t.Fatalf("answers are not valid JSON: %v", err)
	}
	if !maps.Equal(answers, map[string]bool{"headId": false}) {
		t.Errorf("answers = %v", answers)
	}
}

func TestCreateWithoutAnswers(t *testing.T) {
	s := testStore(t)
	in := sample()
	in.Answers = nil // must be saved as {}

	created, err := s.Create(context.Background(), in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if string(created.Answers) != "{}" {
		t.Errorf("answers = %s, want {}", created.Answers)
	}
}

func TestGetByRefNotFound(t *testing.T) {
	s := testStore(t)
	_, err := s.GetByRef(context.Background(), "APP-NOPE22")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// SQL injection 1: a "bad note" is saved as plain text, and nothing else happens.
func TestSQLInjectionIsStoredAsText(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	evil := `Evil'); DROP TABLE organizer_applications; --`

	in := sample()
	in.OrgName = ptr(evil)
	created, err := s.Create(ctx, in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := s.GetByRef(ctx, created.Ref)
	if err != nil {
		t.Fatalf("GetByRef: %v (did the table get deleted?)", err)
	}
	if *got.OrgName != evil {
		t.Errorf("OrgName = %q, want it saved exactly as typed", *got.OrgName)
	}
}

// SQL injection 2: the librarian trick "' OR '1'='1" must find NOTHING.
func TestGetByRefInjectionFindsNothing(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if _, err := s.Create(ctx, sample()); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err := s.GetByRef(ctx, `' OR '1'='1`)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound (an injection would return a real row)", err)
	}
}

// Same ref twice: we control the "dice" so the rare case happens every time.
func TestRefCollisionRetries(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	refs := []string{"APP-AAAAAA", "APP-AAAAAA", "APP-BBBBBB"}
	s.newRef = func() string { r := refs[0]; refs = refs[1:]; return r }

	first, err := s.Create(ctx, sample())
	if err != nil || first.Ref != "APP-AAAAAA" {
		t.Fatalf("first: ref=%q err=%v", first.Ref, err)
	}
	second, err := s.Create(ctx, sample())
	if err != nil || second.Ref != "APP-BBBBBB" {
		t.Fatalf("second should retry and get APP-BBBBBB: ref=%q err=%v", second.Ref, err)
	}

	// If EVERY try is taken, give up with an error instead of looping forever.
	s.newRef = func() string { return "APP-AAAAAA" }
	if _, err := s.Create(ctx, sample()); err == nil {
		t.Fatal("expected an error when every ref is taken")
	}
}

func TestListPendingOldestFirst(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	a, _ := s.Create(ctx, sample())
	b, _ := s.Create(ctx, sample())
	c, _ := s.Create(ctx, sample())

	// b approved → NOT in the queue. c sent 2 days ago → comes first.
	if _, err := s.db.Exec(ctx, `UPDATE organizer_applications SET status = 'approved' WHERE ref = $1`, b.Ref); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE organizer_applications SET submitted_at = now() - interval '2 days' WHERE ref = $1`, c.Ref); err != nil {
		t.Fatal(err)
	}

	list, err := s.ListPending(ctx, 20)
	if err != nil {
		t.Fatalf("ListPending: %v", err)
	}
	var got []string
	for _, x := range list {
		got = append(got, x.Ref)
	}
	if want := []string{c.Ref, a.Ref}; !slices.Equal(got, want) {
		t.Errorf("queue = %v, want %v", got, want)
	}
}

func auditCount(t *testing.T, s *Store, id uuid.UUID) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(context.Background(),
		`SELECT count(*) FROM application_reviews WHERE application_id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDecideApprovesAndWritesAudit(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	app, _ := s.Create(ctx, sample())

	got, err := s.Decide(ctx, app.Ref, "approved", nil, "Tsion")
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if got.Status != "approved" || got.ReviewedAt == nil {
		t.Errorf("status=%q reviewedAt=%v", got.Status, got.ReviewedAt)
	}
	if n := auditCount(t, s, app.ID); n != 1 {
		t.Errorf("audit rows = %d, want 1", n)
	}
}

func TestDecideTwiceConflicts(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	app, _ := s.Create(ctx, sample())

	if _, err := s.Decide(ctx, app.Ref, "approved", nil, "A"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide(ctx, app.Ref, "rejected", ptr("too late"), "B"); !errors.Is(err, ErrNotPending) {
		t.Fatalf("err = %v, want ErrNotPending", err)
	}
	if _, err := s.Decide(ctx, "APP-NOPE22", "approved", nil, "A"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// All or nothing: the database refuses "rejected" without a note, so NOTHING may be saved.
func TestDecideFailureRollsBack(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	app, _ := s.Create(ctx, sample())

	if _, err := s.Decide(ctx, app.Ref, "rejected", nil, "A"); err == nil {
		t.Fatal("expected the review_note_required rule to refuse this")
	}
	got, _ := s.GetByRef(ctx, app.Ref)
	if got.Status != "pending" || auditCount(t, s, app.ID) != 0 {
		t.Errorf("half-saved: status=%q audit=%d", got.Status, auditCount(t, s, app.ID))
	}
}

// The race: two reviewers decide at the SAME moment. Exactly one may win.
func TestDecideConcurrentOnlyOneWins(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	app, _ := s.Create(ctx, sample())

	results := make(chan error, 2)
	for _, d := range []string{"approved", "rejected"} {
		go func(d string) {
			_, err := s.Decide(ctx, app.Ref, d, ptr("decided"), "reviewer-"+d)
			results <- err
		}(d)
	}

	wins, conflicts := 0, 0
	for range 2 {
		switch err := <-results; {
		case err == nil:
			wins++
		case errors.Is(err, ErrNotPending):
			conflicts++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Errorf("wins=%d conflicts=%d, want 1 and 1", wins, conflicts)
	}
	if n := auditCount(t, s, app.ID); n != 1 {
		t.Errorf("audit rows = %d, want exactly 1", n)
	}
}

func TestAuditLogIsAppendOnly(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	app, _ := s.Create(ctx, sample())
	if _, err := s.Decide(ctx, app.Ref, "approved", nil, "A"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.db.Exec(ctx, `UPDATE application_reviews SET reviewer = 'someone else'`); err == nil {
		t.Error("UPDATE on the audit log must be refused")
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM application_reviews`); err == nil {
		t.Error("DELETE on the audit log must be refused")
	}
}

func TestListQueueCursorPages(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	for range 5 {
		if _, err := s.Create(ctx, sample()); err != nil {
			t.Fatal(err)
		}
	}

	var all []string
	after := Cursor{}
	for page := 1; ; page++ {
		rows, next, err := s.ListQueue(ctx, "pending", after, 2)
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		for _, r := range rows {
			all = append(all, r.Ref)
		}
		if next == nil {
			break
		}
		if page > 5 {
			t.Fatal("pagination never ends")
		}
		after = *next
	}

	if len(all) != 5 {
		t.Fatalf("got %d applications across pages, want 5: %v", len(all), all)
	}
	seen := map[string]bool{}
	for _, ref := range all {
		if seen[ref] {
			t.Fatalf("%s appeared on two pages", ref)
		}
		seen[ref] = true
	}
}