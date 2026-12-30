package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"billevents/backend/internal/events"
	evgen "billevents/backend/internal/events/gen"
)

type fakeEvents struct {
	gotFilter *events.Filter // nil = ListPublic was never called
	gotSlug   string
}

func (f *fakeEvents) ListPublic(_ context.Context, flt events.Filter, _ events.Cursor, _ int) ([]evgen.ListPublicEventsRow, *events.Cursor, error) {
	f.gotFilter = &flt
	return []evgen.ListPublicEventsRow{{Slug: "addis-jazz-night", Title: "Addis Jazz Night", Status: "published",
		StartsAt: time.Now().Add(48 * time.Hour), PriceFromSantim: 25000}}, nil, nil
}

func (f *fakeEvents) GetPublic(_ context.Context, slug string) (events.Detail, error) {
	f.gotSlug = slug
	if slug != "addis-jazz-night" {
		return events.Detail{}, events.ErrNotFound
	}
	return events.Detail{Event: evgen.Event{Slug: slug, Title: "Addis Jazz Night", Status: "published"}}, nil
}

func eventDeps(f *fakeEvents) Deps {
	d := devDeps(&fakeStore{})
	d.Events = f
	return d
}

func TestListEvents(t *testing.T) {
	f := &fakeEvents{}
	rec := serve(t, eventDeps(f), httptest.NewRequest(http.MethodGet, "/events?category=music&q=%20jazz%20&featured=true", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (body %s)", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Cache-Control"); got != publicCache {
		t.Errorf("Cache-Control = %q", got)
	}
	if f.gotFilter == nil || f.gotFilter.Category != "music" || f.gotFilter.Search != "jazz" || !f.gotFilter.FeaturedOnly {
		t.Errorf("filter = %+v", f.gotFilter)
	}
	items, _ := decode(t, rec)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["priceFromSantim"] != float64(25000) {
		t.Errorf("items = %v", items)
	}
}

func TestListEventsRejectsBadInput(t *testing.T) {
	cases := []struct {
		name, path string
		want       int
	}{
		{"bad category", "/events?category=Music%20!", http.StatusUnprocessableEntity},
		{"bad cursor", "/events?cursor=not-a-cursor", http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeEvents{}
			rec := serve(t, eventDeps(f), httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			if f.gotFilter != nil {
				t.Error("bad input must never reach the database")
			}
		})
	}
}

func TestGetEvent(t *testing.T) {
	cases := []struct {
		name, path string
		want       int
		reaches    bool
	}{
		{"found", "/events/addis-jazz-night", http.StatusOK, true},
		{"unknown", "/events/no-such-event", http.StatusNotFound, true},
		{"not a slug", "/events/Bad_Slug!", http.StatusNotFound, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeEvents{}
			rec := serve(t, eventDeps(f), httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			if (f.gotSlug != "") != tc.reaches {
				t.Errorf("reached the store = %v, want %v", f.gotSlug != "", tc.reaches)
			}
		})
	}
}
