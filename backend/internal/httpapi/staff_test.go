package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"billevents/backend/internal/applications"
	"billevents/backend/internal/applications/gen"
)

const testStaffKey = "test-staff-key-0123456789abcdef-0123"

type fakeStaff struct {
	decideErr error
	decided   string // "" = Decide was never called
}

func (f *fakeStaff) ListQueue(context.Context, string, applications.Cursor, int) ([]gen.ListApplicationQueueRow, *applications.Cursor, error) {
	return []gen.ListApplicationQueueRow{}, nil, nil
}

func (f *fakeStaff) GetByRef(_ context.Context, ref string) (gen.OrganizerApplication, error) {
	return gen.OrganizerApplication{Ref: ref, Status: "pending", Answers: []byte("{}")}, nil
}

func (f *fakeStaff) Decide(_ context.Context, ref, d string, _ *string, _ string) (gen.OrganizerApplication, error) {
	if f.decideErr != nil {
		return gen.OrganizerApplication{}, f.decideErr
	}
	f.decided = d
	return gen.OrganizerApplication{Ref: ref, Status: d, Answers: []byte("{}")}, nil
}
func (f *fakeStaff) CountByStatus(context.Context) (map[string]int64, error) {
	return map[string]int64{"pending": 2}, nil
}

func (f *fakeStaff) ListReviews(context.Context, string, int64, int) ([]gen.ListReviewsRow, int64, error) {
	return []gen.ListReviewsRow{}, 0, nil
}

func TestStaffStatsListsEveryStatus(t *testing.T) {
	rec := serve(t, staffDeps(&fakeStaff{}), staffReq(t, http.MethodGet, "/staff/stats", testStaffKey, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (body %s)", rec.Code, rec.Body)
	}
	var body struct {
		Applications map[string]int64 `json:"applications"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Applications) != 4 || body.Applications["pending"] != 2 {
		t.Errorf("applications = %v, want all 4 statuses with pending 2", body.Applications)
	}
}

func staffDeps(f *fakeStaff) Deps {
	d := devDeps(&fakeStore{})
	d.Staff = f
	d.StaffKey = testStaffKey
	return d
}

func staffReq(t *testing.T, method, path, key string, body any) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Staff-Name", "Tsion")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	return req
}

func TestStaffRoutesNeedTheKey(t *testing.T) {
	for _, key := range []string{"", "wrong-key"} {
		f := &fakeStaff{}
		rec := serve(t, staffDeps(f), staffReq(t, http.MethodPost, "/staff/applications/APP-TEST22/decision", key,
			map[string]string{"decision": "approved"}))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("key %q: status = %d, want 401", key, rec.Code)
		}
		if f.decided != "" {
			t.Error("an unauthorized request reached the store")
		}
	}
}

func TestDecisionRules(t *testing.T) {
	cases := []struct {
		name string
		body map[string]string
		err  error
		want int
	}{
		{"approve", map[string]string{"decision": "approved"}, nil, http.StatusOK},
		{"reject needs a reason", map[string]string{"decision": "rejected"}, nil, http.StatusUnprocessableEntity},
		{"unknown decision", map[string]string{"decision": "maybe"}, nil, http.StatusUnprocessableEntity},
		{"already decided", map[string]string{"decision": "approved"}, applications.ErrNotPending, http.StatusConflict},
		{"unknown ref", map[string]string{"decision": "approved"}, applications.ErrNotFound, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeStaff{decideErr: tc.err}
			rec := serve(t, staffDeps(f), staffReq(t, http.MethodPost, "/staff/applications/APP-TEST22/decision", testStaffKey, tc.body))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

func TestBadCursorIsRejected(t *testing.T) {
	// Valid URL text, but not a bookmark we ever handed out.
	for _, cursor := range []string{"!!!", "not-a-cursor"} {
		rec := serve(t, staffDeps(&fakeStaff{}), staffReq(t, http.MethodGet, "/staff/applications?cursor="+cursor, testStaffKey, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("cursor %q: status = %d, want 400", cursor, rec.Code)
		}
	}
}