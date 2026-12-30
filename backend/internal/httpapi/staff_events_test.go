package httpapi

import (
	"context"
	"net/http"
	"testing"

	"billevents/backend/internal/events"
	evgen "billevents/backend/internal/events/gen"
)

type fakeStaffEvents struct {
	actErr error
	acted  string // "" = Act was never called
}

func (f *fakeStaffEvents) ListAll(context.Context, string, events.Cursor, int) ([]evgen.ListStaffEventsRow, *events.Cursor, error) {
	return []evgen.ListStaffEventsRow{}, nil, nil
}
func (f *fakeStaffEvents) CountByStatus(context.Context) (map[string]int64, error) {
	return map[string]int64{"pending_review": 2}, nil
}
func (f *fakeStaffEvents) GetAny(_ context.Context, slug string) (events.StaffDetail, error) {
	return events.StaffDetail{Event: evgen.Event{Slug: slug, Status: "pending_review"}}, nil
}
func (f *fakeStaffEvents) Act(_ context.Context, slug, action string, _ *string, _ string) (evgen.Event, error) {
	if f.actErr != nil {
		return evgen.Event{}, f.actErr
	}
	f.acted = action
	return evgen.Event{Slug: slug, Status: "approved"}, nil
}

func TestStaffEventActions(t *testing.T) {
	const path = "/staff/events/coffee-festival/action"
	cases := []struct {
		name string
		key  string
		body map[string]string
		err  error
		want int
	}{
		{"approve", testStaffKey, map[string]string{"action": "approve"}, nil, http.StatusOK},
		{"no key", "", map[string]string{"action": "approve"}, nil, http.StatusUnauthorized},
		{"reject needs a reason", testStaffKey, map[string]string{"action": "reject"}, nil, http.StatusUnprocessableEntity},
		{"unknown action", testStaffKey, map[string]string{"action": "erase"}, nil, http.StatusUnprocessableEntity},
		{"wrong status", testStaffKey, map[string]string{"action": "publish"}, events.ErrNotAllowed, http.StatusConflict},
		{"unknown event", testStaffKey, map[string]string{"action": "approve"}, events.ErrNotFound, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeStaffEvents{actErr: tc.err}
			deps := staffDeps(&fakeStaff{})
			deps.StaffEvents = f
			rec := serve(t, deps, staffReq(t, http.MethodPost, path, tc.key, tc.body))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
			if tc.want != http.StatusOK && f.acted != "" {
				t.Error("a refused request reached the store")
			}
		})
	}
}
