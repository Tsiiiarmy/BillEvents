package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"billevents/backend/internal/events"
	evgen "billevents/backend/internal/events/gen"
)

type fakeOrganizerEvents struct{ created *events.Draft }

func (f *fakeOrganizerEvents) CreateDraft(_ context.Context, _ uuid.UUID, d events.Draft) (evgen.Event, error) {
	f.created = &d
	return evgen.Event{Slug: "my-event-7kq2", Status: "draft"}, nil
}
func (f *fakeOrganizerEvents) UpdateDraft(context.Context, uuid.UUID, string, events.Draft) (evgen.Event, error) {
	return evgen.Event{}, nil
}
func (f *fakeOrganizerEvents) ListOwned(context.Context, uuid.UUID) ([]evgen.ListOwnedEventsRow, error) {
	return []evgen.ListOwnedEventsRow{}, nil
}
func (f *fakeOrganizerEvents) GetOwned(context.Context, uuid.UUID, string) (events.StaffDetail, error) {
	return events.StaffDetail{}, events.ErrNotFound
}
func (f *fakeOrganizerEvents) OrganizerAct(context.Context, uuid.UUID, string, string, string) (evgen.Event, error) {
	return evgen.Event{}, events.ErrNotAllowed
}

func TestOrganizerCreateEvent(t *testing.T) {
	good := map[string]any{
		"title": "Lalibela Night Market", "category": "food_drink", "venue": "Town Square", "city": "Lalibela",
		"startsAt": time.Now().Add(72 * time.Hour).Format(time.RFC3339),
		"tickets":  []map[string]any{{"name": "Regular", "priceSantim": 20000}},
	}
	past := map[string]any{}
	for k, v := range good {
		past[k] = v
	}
	past["startsAt"] = "2020-01-01T10:00:00Z"

	cases := []struct {
		name string
		ref  string
		body map[string]any
		want int
	}{
		{"approved organizer", "APP-APPRVD", good, http.StatusCreated},
		{"no ref", "", good, http.StatusUnauthorized},
		{"unknown ref", "APP-ZZZZZZ", good, http.StatusUnauthorized},
		{"not approved yet", "APP-TEST22", good, http.StatusForbidden},
		{"date in the past", "APP-APPRVD", past, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeOrganizerEvents{}
			deps := devDeps(&fakeStore{})
			deps.OrganizerEvents = f

			b, _ := json.Marshal(tc.body)
			req := httptest.NewRequest(http.MethodPost, "/organizer/events", bytes.NewReader(b))
			req.Header.Set("Content-Type", "application/json")
			if tc.ref != "" {
				req.Header.Set("X-Application-Ref", tc.ref)
			}
			rec := serve(t, deps, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
			if (f.created != nil) != (tc.want == http.StatusCreated) {
				t.Errorf("reached the store = %v", f.created != nil)
			}
		})
	}
}