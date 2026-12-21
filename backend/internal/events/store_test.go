package events

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/google/uuid"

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
		if _, err := pool.Exec(ctx, `TRUNCATE event_images, event_owners, event_reviews, ticket_tiers, events, application_reviews, application_documents, organizer_applications`); err != nil {
		t.Fatalf("empty tables (did you run the migrations on the test database?): %v", err)
	}
	return NewStore(pool)
}

func add(t *testing.T, s *Store, slug, category, city, status string, startsIn time.Duration) {
	t.Helper()
	if _, err := s.db.Exec(context.Background(), `
		INSERT INTO events (slug, title, category, venue, city, starts_at, status)
		VALUES ($1, $2, $3, 'Venue', $4, $5, $6)`,
		slug, "Title "+slug, category, city, time.Now().Add(startsIn), status); err != nil {
		t.Fatal(err)
	}
}

func slugs(t *testing.T, s *Store, f Filter) []string {
	t.Helper()
	rows, _, err := s.ListPublic(context.Background(), f, Cursor{}, 20)
	if err != nil {
		t.Fatalf("ListPublic: %v", err)
	}
	out := []string{}
	for _, r := range rows {
		out = append(out, r.Slug)
	}
	return out
}

func TestListPublicShowsOnlyUpcomingPublicEvents(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	day := 24 * time.Hour

	add(t, s, "jazz", "music", "Addis Ababa", "published", 2*day)
	add(t, s, "expo", "conferences", "Adama", "published", 1*day)
	add(t, s, "full", "music", "Adama", "sold_out", 3*day)
	add(t, s, "secret", "music", "Addis Ababa", "draft", 1*day)  // not public
	add(t, s, "old", "music", "Addis Ababa", "published", -2*day) // already over

	for _, price := range []int64{50000, 20000} {
		if _, err := s.db.Exec(ctx, `INSERT INTO ticket_tiers (event_id, code, name, price_santim)
			SELECT id, $1, 'Tier', $2 FROM events WHERE slug = 'jazz'`, "t"+time.Duration(price).String(), price); err != nil {
			t.Fatal(err)
		}
	}

	if got, want := slugs(t, s, Filter{}), []string{"expo", "jazz", "full"}; !slices.Equal(got, want) {
		t.Errorf("all = %v, want %v (soonest first, no draft, no past)", got, want)
	}
	if got, want := slugs(t, s, Filter{Category: "music"}), []string{"jazz", "full"}; !slices.Equal(got, want) {
		t.Errorf("music = %v, want %v", got, want)
	}
	if got, want := slugs(t, s, Filter{City: "Adama"}), []string{"expo", "full"}; !slices.Equal(got, want) {
		t.Errorf("Adama = %v, want %v", got, want)
	}
	if got, want := slugs(t, s, Filter{Search: "JAZ"}), []string{"jazz"}; !slices.Equal(got, want) {
		t.Errorf("search = %v, want %v (case must not matter)", got, want)
	}

	rows, _, _ := s.ListPublic(ctx, Filter{Search: "jazz"}, Cursor{}, 20)
	if len(rows) != 1 || rows[0].PriceFromSantim != 20000 {
		t.Errorf("lowest price = %+v, want 20000", rows)
	}
	if _, err := s.GetPublic(ctx, "secret"); err != ErrNotFound {
		t.Errorf("a draft must not be readable: err = %v", err)
	}
}

func TestListPublicPagesWithoutRepeats(t *testing.T) {
	s := testStore(t)
	for i, slug := range []string{"a", "b", "c", "d", "e"} {
		add(t, s, slug, "music", "Addis Ababa", "published", time.Duration(i+1)*time.Hour)
	}

	var all []string
	after := Cursor{}
	for page := 1; page <= 5; page++ {
		rows, next, err := s.ListPublic(context.Background(), Filter{}, after, 2)
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		for _, r := range rows {
			all = append(all, r.Slug)
		}
		if next == nil {
			break
		}
		after = *next
	}
	if want := []string{"a", "b", "c", "d", "e"}; !slices.Equal(all, want) {
		t.Errorf("pages gave %v, want %v", all, want)
	}
}

func TestActFollowsTheLifecycle(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	add(t, s, "expo", "music", "Addis Ababa", "pending_review", 48*time.Hour)

	if got := slugs(t, s, Filter{}); len(got) != 0 {
		t.Fatalf("an unreviewed event is public: %v", got)
	}

	why := "Venue permit expired"
	steps := []struct {
		action string
		note   *string
		want   string
	}{
		{"approve", nil, "approved"},
		{"publish", nil, "published"},
		{"feature", nil, "published"},
		{"unpublish", &why, "approved"},
	}
	for i, st := range steps {
		ev, err := s.Act(ctx, "expo", st.action, st.note, "Tsion")
		if err != nil || ev.Status != st.want {
			t.Fatalf("%s: status=%q err=%v, want %q", st.action, ev.Status, err, st.want)
		}
		if i == 1 && !slices.Equal(slugs(t, s, Filter{}), []string{"expo"}) {
			t.Error("a published event must be public")
		}
	}

	d, err := s.GetAny(ctx, "expo")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.History) != 4 || d.History[0].Action != "unpublish" || d.History[0].FromStatus != "published" {
		t.Errorf("history = %+v, want 4 lines, newest first", d.History)
	}
}

func TestActRefusesIllegalMoves(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	add(t, s, "sketch", "music", "Addis Ababa", "draft", 48*time.Hour)

	for _, action := range []string{"publish", "approve", "feature"} {
		if _, err := s.Act(ctx, "sketch", action, nil, "Tsion"); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s on a draft: err = %v, want ErrNotAllowed", action, err)
		}
	}
	if _, err := s.Act(ctx, "sketch", "delete-everything", nil, "Tsion"); !errors.Is(err, ErrUnknownAction) {
		t.Errorf("err = %v, want ErrUnknownAction", err)
	}
	if _, err := s.Act(ctx, "nope", "approve", nil, "Tsion"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	d, _ := s.GetAny(ctx, "sketch")
	if d.Event.Status != "draft" || len(d.History) != 0 {
		t.Errorf("a refused action left traces: status=%q history=%d", d.Event.Status, len(d.History))
	}
}

// Two staff members act on the same event at the same moment. The row lock lets exactly one win.
func TestActConcurrentOnlyOneWins(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	add(t, s, "race", "music", "Addis Ababa", "pending_review", 48*time.Hour)

	why := "Not suitable"
	results := make(chan error, 2)
	go func() { _, err := s.Act(ctx, "race", "approve", nil, "A"); results <- err }()
	go func() { _, err := s.Act(ctx, "race", "reject", &why, "B"); results <- err }()

	wins, refused := 0, 0
	for range 2 {
		switch err := <-results; {
		case err == nil:
			wins++
		case errors.Is(err, ErrNotAllowed):
			refused++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	d, _ := s.GetAny(ctx, "race")
	if wins != 1 || refused != 1 || len(d.History) != 1 {
		t.Errorf("wins=%d refused=%d history=%d, want 1, 1 and 1", wins, refused, len(d.History))
	}
}

// newOwner inserts an approved application to own events.
func newOwner(t *testing.T, s *Store, ref string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := s.db.QueryRow(context.Background(), `
		INSERT INTO organizer_applications
			(ref, status, event_kinds, event_size, email, fayda_sub, full_name, phone, id_last4,
			 fayda_verified_at, organizer_type, city, agreed_accurate_at)
		VALUES ($1, 'approved', ARRAY['music'], 'small', 'owner@example.com', 'sub', 'Owner', '+251911234567', '1234',
			now(), 'individual', 'Addis Ababa', now())
		RETURNING id`, ref).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOrganizerCreatesSubmitsAndPublishes(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	me, other := newOwner(t, s, "APP-AAAAAA"), newOwner(t, s, "APP-BBBBBB")

	d := Draft{
		Title: "Lalibela Night Market!", Category: "food_drink", Venue: "Town Square", City: "Lalibela",
		StartsAt: time.Now().Add(72 * time.Hour),
		Tiers:    []DraftTier{{Code: "regular", Name: "Regular", PriceSantim: 20000, Quantity: 150}},
	}
	ev, err := s.CreateDraft(ctx, me, d)
	if err != nil {
		t.Fatalf("CreateDraft: %v", err)
	}
	if ev.Status != "draft" || !strings.HasPrefix(ev.Slug, "lalibela-night-market-") {
		t.Fatalf("status=%q slug=%q", ev.Status, ev.Slug)
	}

	// Someone else's event looks exactly like one that doesn't exist.
	if _, err := s.OrganizerAct(ctx, other, ev.Slug, "submit", "Other"); !errors.Is(err, ErrNotFound) {
		t.Errorf("another organizer: err = %v, want ErrNotFound", err)
	}
	// No skipping the review.
	if _, err := s.OrganizerAct(ctx, me, ev.Slug, "publish", "Me"); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("publish before review: err = %v, want ErrNotAllowed", err)
	}

	if got, err := s.OrganizerAct(ctx, me, ev.Slug, "submit", "Me"); err != nil || got.Status != "pending_review" {
		t.Fatalf("submit: status=%q err=%v", got.Status, err)
	}
	// What staff are reviewing must not change underneath them.
	if _, err := s.UpdateDraft(ctx, me, ev.Slug, d); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("edit while in review: err = %v, want ErrNotAllowed", err)
	}
	if _, err := s.Act(ctx, ev.Slug, "approve", nil, "Staff"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.OrganizerAct(ctx, me, ev.Slug, "publish", "Me"); err != nil || got.Status != "published" {
		t.Fatalf("publish: status=%q err=%v", got.Status, err)
	}

	if !slices.Contains(slugs(t, s, Filter{}), ev.Slug) {
		t.Error("a published event must be on the public list")
	}
	mine, _ := s.ListOwned(ctx, me)
	theirs, _ := s.ListOwned(ctx, other)
	if len(mine) != 1 || len(theirs) != 0 {
		t.Errorf("mine=%d theirs=%d, want 1 and 0", len(mine), len(theirs))
	}
}

func TestPhotosAndStockStayInTheirLanes(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	me := newOwner(t, s, "APP-AAAAAA")
	ev, err := s.CreateDraft(ctx, me, Draft{
		Title: "Photo Test", Category: "music", Description: "x", Venue: "Hall", City: "Addis Ababa",
		StartsAt: time.Now().Add(72 * time.Hour),
		Tiers:    []DraftTier{{Code: "regular", Name: "Regular", PriceSantim: 20000, Quantity: 150}},
	})
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < MaxImages; i++ {
		key := strings.Repeat("a", 31) + string(rune('0'+i)) + ".jpg"
		if _, err := s.AddImage(ctx, me, ev.Slug, NewImage{StorageKey: key, ContentType: "image/jpeg", SizeBytes: 1000, Width: 800, Height: 400}); err != nil {
			t.Fatalf("photo %d: %v", i+1, err)
		}
	}
	extra := NewImage{StorageKey: strings.Repeat("b", 32) + ".jpg", ContentType: "image/jpeg", SizeBytes: 1000, Width: 800, Height: 400}
	if _, err := s.AddImage(ctx, me, ev.Slug, extra); !errors.Is(err, ErrTooManyImages) {
		t.Errorf("7th photo: err = %v, want ErrTooManyImages", err)
	}

	d, err := s.GetOwned(ctx, me, ev.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Images) != MaxImages || d.Tiers[0].Quantity != 150 {
		t.Errorf("owner sees images=%d quantity=%d, want %d and 150", len(d.Images), d.Tiers[0].Quantity, MaxImages)
	}

	// After submitting, the event is locked: no more photo changes.
	if _, err := s.OrganizerAct(ctx, me, ev.Slug, "submit", "Me"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveImage(ctx, me, ev.Slug, d.Images[0].ID); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("remove while in review: err = %v, want ErrNotAllowed", err)
	}
}