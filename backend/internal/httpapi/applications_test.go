package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"billevents/backend/internal/applications"
	"billevents/backend/internal/applications/gen"
)

// fakeStore pretends to be the database and remembers what Create received.
type fakeStore struct {
	got *gen.CreateApplicationParams // nil = Create was never called
	err error
}

func (f *fakeStore) Create(_ context.Context, in gen.CreateApplicationParams) (gen.OrganizerApplication, error) {
	f.got = &in
	if f.err != nil {
		return gen.OrganizerApplication{}, f.err
	}
	now := time.Now()
	return gen.OrganizerApplication{Ref: "APP-TEST22", Status: "pending", SubmittedAt: now, UpdatedAt: now}, nil
}

func (f *fakeStore) GetByRef(_ context.Context, ref string) (gen.OrganizerApplication, error) {
		if ref == "APP-APPRVD" {
		return gen.OrganizerApplication{Ref: ref, Status: "approved", FullName: "Abebe Kebede"}, nil
	}
	
	if ref != "APP-TEST22" {
		return gen.OrganizerApplication{}, applications.ErrNotFound
	}
	now := time.Now()
	return gen.OrganizerApplication{Ref: ref, Status: "pending", FullName: "Abebe Kebede",
		Phone: "+251911234567", SubmittedAt: now, UpdatedAt: now}, nil
}

func devDeps(store *fakeStore) Deps {
	return Deps{DB: fakePinger{}, Applications: store,
		CORSOrigins: []string{"http://localhost:5174"}, AllowDevIdentity: true}
}

func serve(t *testing.T, deps Deps, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r, err := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), deps)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func postJSON(t *testing.T, body any) *http.Request {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/applications", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %v (body: %s)", err, rec.Body.String())
	}
	return body
}

// validBody returns a FRESH valid request each time, so tests can change it freely.
func validBody() map[string]any {
	return map[string]any{
		"eventKinds":     []string{"festivals", "music"},
		"eventSize":      "medium",
		"email":          "  Abebe@Example.com ",
		"phone":          "0911 234 567",
		"organizerType":  "company",
		"orgName":        "Addis Events PLC",
		"city":           "Addis Ababa",
		"answers":        map[string]bool{"vat": true},
		"agreedAccurate": true,
		"identity": map[string]any{
			"faydaSub": "demo-sub-1", "fullName": "Abebe Kebede",
			"idLast4": "9012", "dateOfBirth": "1995-03-14",
		},
	}
}

func TestCreateApplication(t *testing.T) {
	store := &fakeStore{}
	rec := serve(t, devDeps(store), postJSON(t, validBody()))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if loc := rec.Header().Get("Location"); loc != "/applications/APP-TEST22" {
		t.Errorf("Location = %q", loc)
	}
	if body := decode(t, rec); body["ref"] != "APP-TEST22" || body["status"] != "pending" {
		t.Errorf("body = %v", body)
	}

	got := store.got
	if got == nil {
		t.Fatal("store.Create was not called")
	}
	if got.Email != "abebe@example.com" {
		t.Errorf("email not normalised: %q", got.Email)
	}
	if got.Phone != "+251911234567" {
		t.Errorf("phone not normalised: %q", got.Phone)
	}
	if got.OrgName == nil || *got.OrgName != "Addis Events PLC" {
		t.Errorf("OrgName = %v", got.OrgName)
	}
	if got.Ref != "" {
		t.Errorf("handler must not choose the ref, got %q", got.Ref)
	}
	if got.FaydaVerifiedAt.IsZero() || got.AgreedAccurateAt.IsZero() {
		t.Error("the server must set the timestamps")
	}
}

func TestCreateApplicationValidation(t *testing.T) {
	cases := []struct {
		name  string
		field string
		edit  func(b map[string]any)
	}{
		{"bad email", "email", func(b map[string]any) { b["email"] = "not-an-email" }},
		{"bad phone", "phone", func(b map[string]any) { b["phone"] = "12345" }},
		{"unknown organizer type", "organizerType", func(b map[string]any) { b["organizerType"] = "pirate" }},
		{"company without name", "orgName", func(b map[string]any) { delete(b, "orgName") }},
		{"no event kinds", "eventKinds", func(b map[string]any) { b["eventKinds"] = []string{} }},
		{"other without text", "otherKind", func(b map[string]any) { b["eventKinds"] = []string{"other"} }},
		{"not agreed", "agreedAccurate", func(b map[string]any) { b["agreedAccurate"] = false }},
		{"no identity", "identity", func(b map[string]any) { delete(b, "identity") }},
		{"bad id digits", "identity.idLast4", func(b map[string]any) { b["identity"].(map[string]any)["idLast4"] = "12a4" }},
		{"future birthday", "identity.dateOfBirth", func(b map[string]any) { b["identity"].(map[string]any)["dateOfBirth"] = "2999-01-01" }},
		{"city too long", "city", func(b map[string]any) { b["city"] = strings.Repeat("x", 101) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{}
			body := validBody()
			tc.edit(body)

			rec := serve(t, devDeps(store), postJSON(t, body))
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422 (body %s)", rec.Code, rec.Body)
			}
			fields, _ := decode(t, rec)["fields"].(map[string]any)
			if fields[tc.field] == nil {
				t.Errorf("no error for %q, got %v", tc.field, fields)
			}
			if store.got != nil {
				t.Error("invalid input must never reach the database")
			}
		})
	}
}

func TestCreateApplicationRejectsBadRequests(t *testing.T) {
	sneaky := validBody()
	sneaky["status"] = "approved" // trying to approve yourself

	huge := validBody()
	huge["city"] = strings.Repeat("x", 70<<10) // 70 KB

	wrongType := postJSON(t, validBody())
	wrongType.Header.Set("Content-Type", "text/plain")

	broken := httptest.NewRequest(http.MethodPost, "/applications", strings.NewReader(`{"email":`))
	broken.Header.Set("Content-Type", "application/json")

	cases := []struct {
		name string
		req  *http.Request
		want int
	}{
		{"status smuggled in", postJSON(t, sneaky), http.StatusBadRequest},
		{"broken JSON", broken, http.StatusBadRequest},
		{"wrong content type", wrongType, http.StatusUnsupportedMediaType},
		{"body too large", postJSON(t, huge), http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{}
			rec := serve(t, devDeps(store), tc.req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
			if store.got != nil {
				t.Error("a rejected request must never reach the database")
			}
		})
	}
}

func TestCreateApplicationOffInProduction(t *testing.T) {
	store := &fakeStore{}
	deps := devDeps(store)
	deps.AllowDevIdentity = false

	rec := serve(t, deps, postJSON(t, validBody()))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want 501", rec.Code)
	}
	if store.got != nil {
		t.Error("nothing may be saved without verified identity")
	}
}

func TestCreateApplicationHidesStoreErrors(t *testing.T) {
	store := &fakeStore{err: errors.New("dial tcp 127.0.0.1:5432: connection refused")}
	rec := serve(t, devDeps(store), postJSON(t, validBody()))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "5432") {
		t.Errorf("response leaks internal details: %s", rec.Body)
	}
}

func TestGetApplication(t *testing.T) {
	cases := []struct {
		name string
		path string
		want int
	}{
		{"found", "/applications/APP-TEST22", http.StatusOK},
		{"lowercase works", "/applications/app-test22", http.StatusOK},
		{"unknown ref", "/applications/APP-ZZZZZZ", http.StatusNotFound},
		{"injection attempt", "/applications/'%20OR%20'1'='1", http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, devDeps(&fakeStore{}), httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			// Privacy: the public status view never shows personal data.
			if strings.Contains(rec.Body.String(), "Abebe") || strings.Contains(rec.Body.String(), "+251") {
				t.Errorf("status view leaks personal data: %s", rec.Body)
			}
		})
	}
}

func TestCORSPreflight(t *testing.T) {
	cases := []struct {
		name    string
		origin  string
		want    int
		allowed bool
	}{
		{"organizer app", "http://localhost:5174", http.StatusNoContent, true},
		{"unknown website", "https://evil.example", http.StatusForbidden, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodOptions, "/applications", nil)
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Access-Control-Request-Method", "POST")
			req.Header.Set("Access-Control-Request-Headers", "content-type")

			rec := serve(t, devDeps(&fakeStore{}), req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			got := rec.Header().Get("Access-Control-Allow-Origin")
			if tc.allowed && got != tc.origin {
				t.Errorf("Allow-Origin = %q, want %q", got, tc.origin)
			}
			if !tc.allowed && got != "" {
				t.Errorf("unknown site was allowed: %q", got)
			}
		})
	}
}