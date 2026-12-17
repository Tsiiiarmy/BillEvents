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

	if _, err := pool.Exec(ctx, `TRUNCATE application_documents, organizer_applications`); err != nil {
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