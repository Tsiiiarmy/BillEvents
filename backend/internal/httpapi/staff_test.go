package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"billevents/backend/internal/accounts"
	"billevents/backend/internal/applications"
	"billevents/backend/internal/applications/gen"
)

// Session tickets the fake login knows. testStaffKey keeps its old name so every
// staff test still reads the same; it now means "signed in as the Owner".
const testStaffKey = "owner-ticket"

var staffTickets = map[string]accounts.User{
	"owner-ticket":      {ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000001"), Name: "Tsion Getachew", Email: "tsion@example.com", Role: "owner"},
	"compliance-ticket": {ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000002"), Name: "Hana Bekele", Email: "hana@example.com", Role: "compliance"},
	"auditor-ticket":    {ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000003"), Name: "Dawit Alemu", Email: "dawit@example.com", Role: "auditor"},
	"customer-ticket":   abebe, // a real account, but not staff
}

// staffAccounts is the fake login, taught the tickets above.
type staffAccounts struct{ fakeAccounts }

func (s *staffAccounts) UserForSession(_ context.Context, token string) (accounts.User, error) {
	if u, ok := staffTickets[token]; ok {
		return u, nil
	}
	return accounts.User{}, accounts.ErrNoSession
}

type fakeStaff struct {
	decideErr error
	decided   string // "" = Decide was never called
	reviewer  string // the name the handler passed to the store
}

func (f *fakeStaff) ListQueue(context.Context, string, applications.Cursor, int) ([]gen.ListApplicationQueueRow, *applications.Cursor, error) {
	return []gen.ListApplicationQueueRow{}, nil, nil
}

func (f *fakeStaff) GetByRef(_ context.Context, ref string) (gen.OrganizerApplication, error) {
	return gen.OrganizerApplication{Ref: ref, Status: "pending", Answers: []byte("{}")}, nil
}

func (f *fakeStaff) Decide(_ context.Context, ref, d string, _ *string, reviewer string) (gen.OrganizerApplication, error) {
	if f.decideErr != nil {
		return gen.OrganizerApplication{}, f.decideErr
	}
	f.decided, f.reviewer = d, reviewer
	return gen.OrganizerApplication{Ref: ref, Status: d, Answers: []byte("{}")}, nil
}

func (f *fakeStaff) CountByStatus(context.Context) (map[string]int64, error) {
	return map[string]int64{"pending": 2}, nil
}

func (f *fakeStaff) ListReviews(context.Context, string, int64, int) ([]gen.ListReviewsRow, int64, error) {
	return []gen.ListReviewsRow{}, 0, nil
}

func staffDeps(f *fakeStaff) Deps {
	d := devDeps(&fakeStore{})
	d.Accounts = &staffAccounts{}
	d.Staff = f
	return d
}

// staffReq builds a back office request. ticket "" = not signed in.
func staffReq(t *testing.T, method, path, ticket string, body any) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Staff-Name", "Someone Else") // a lie the server must ignore
	if ticket != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: ticket})
	}
	return req
}

const decisionPath = "/staff/applications/APP-TEST22/decision"

func TestStaffRoutesNeedASession(t *testing.T) {
	for _, ticket := range []string{"", "made-up-ticket"} {
		f := &fakeStaff{}
		rec := serve(t, staffDeps(f), staffReq(t, http.MethodPost, decisionPath, ticket, map[string]string{"decision": "approved"}))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("ticket %q: status = %d, want 401", ticket, rec.Code)
		}
		if f.decided != "" {
			t.Error("an anonymous request reached the store")
		}
	}
}

// The heart of this stage: the SERVER decides what each role may do.
func TestRolesAreEnforcedByTheServer(t *testing.T) {
	approve := map[string]string{"decision": "approved"}
	cases := []struct {
		name, ticket, method, path string
		body                       any
		want                       int
	}{
		{"a customer is not staff", "customer-ticket", http.MethodGet, "/staff/applications", nil, http.StatusForbidden},
		{"a customer can't even see the counts", "customer-ticket", http.MethodGet, "/staff/stats", nil, http.StatusForbidden},
		{"an auditor may read applications", "auditor-ticket", http.MethodGet, "/staff/applications", nil, http.StatusOK},
		{"an auditor may NOT decide", "auditor-ticket", http.MethodPost, decisionPath, approve, http.StatusForbidden},
		{"compliance may decide", "compliance-ticket", http.MethodPost, decisionPath, approve, http.StatusOK},
		{"the owner may decide", "owner-ticket", http.MethodPost, decisionPath, approve, http.StatusOK},
		{"any staff member sees the counts", "auditor-ticket", http.MethodGet, "/staff/stats", nil, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeStaff{}
			rec := serve(t, staffDeps(f), staffReq(t, tc.method, tc.path, tc.ticket, tc.body))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
			if tc.want == http.StatusForbidden && f.decided != "" {
				t.Error("a forbidden request reached the store")
			}
		})
	}
}

func TestReviewerNameComesFromTheAccount(t *testing.T) {
	f := &fakeStaff{}
	rec := serve(t, staffDeps(f), staffReq(t, http.MethodPost, decisionPath, "compliance-ticket", map[string]string{"decision": "approved"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (body %s)", rec.Code, rec.Body)
	}
	if f.reviewer != "Hana Bekele" {
		t.Errorf("reviewer = %q: want the signed-in name, not the header the browser sent", f.reviewer)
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
			rec := serve(t, staffDeps(f), staffReq(t, http.MethodPost, decisionPath, testStaffKey, tc.body))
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

func TestRequestsFromOtherWebsitesCantUseAStaffSession(t *testing.T) {
	req := staffReq(t, http.MethodPost, decisionPath, testStaffKey, map[string]string{"decision": "approved"})
	req.Header.Set("Origin", "https://evil.example")
	f := &fakeStaff{}
	if rec := serve(t, staffDeps(f), req); rec.Code != http.StatusForbidden || f.decided != "" {
		t.Fatalf("status = %d, decided = %q: want 403 and nothing decided", rec.Code, f.decided)
	}
}
