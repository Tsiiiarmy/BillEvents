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
	"github.com/google/uuid"

	"billevents/backend/internal/accounts"
	"billevents/backend/internal/applications"
	"billevents/backend/internal/applications/gen"
	"billevents/backend/internal/fayda"
)

// ── People the fake login knows, beyond the staff in staff_test.go ──
var (
	applicantUser = accounts.User{ID: uuid.MustParse("bbbbbbbb-0000-0000-0000-000000000001"), Name: "Sara Tesfaye", Email: "sara@example.com", Role: "customer"}
	organizerUser = accounts.User{ID: uuid.MustParse("bbbbbbbb-0000-0000-0000-000000000002"), Name: "Meron Haile", Email: "meron@example.com", Role: "customer"}
	approvedAppID = uuid.MustParse("cccccccc-0000-0000-0000-000000000001")
)

func init() {
	staffTickets["applicant-ticket"] = applicantUser // has a PENDING application
	staffTickets["organizer-ticket"] = organizerUser // has an APPROVED application
	// "customer-ticket" (abebe) has an account and no application at all.
}

// fakeStore is the old public store. Nothing routes to it any more; it only fills Deps.
type fakeStore struct{}

func (f *fakeStore) Create(context.Context, gen.CreateApplicationParams) (gen.OrganizerApplication, error) {
	return gen.OrganizerApplication{}, nil
}
func (f *fakeStore) GetByRef(context.Context, string) (gen.OrganizerApplication, error) {
	return gen.OrganizerApplication{}, applications.ErrNotFound
}
func (f *fakeStore) IssueUploadToken(context.Context, uuid.UUID) (string, error) { return "", nil }

// fakeIdentities pretends to be the saved Fayda results.
type fakeIdentities struct {
	missing bool   // nobody has verified
	phone   string // what Fayda gave; "" = none
}

func (f fakeIdentities) Save(context.Context, uuid.UUID, fayda.Identity) error { return nil }
func (f fakeIdentities) Get(context.Context, uuid.UUID) (fayda.Verified, error) {
	if f.missing {
		return fayda.Verified{}, fayda.ErrNotVerified
	}
	born := time.Date(1995, 3, 14, 0, 0, 0, 0, time.UTC)
	v := fayda.Verified{Sub: "fayda-sub-1", FullName: "Abebe From Fayda", Birthdate: &born, VerifiedAt: time.Now()}
	if f.phone != "" {
		v.Phone = &f.phone
	}
	return v, nil
}

type fakeFaydaLogin struct{}

func (fakeFaydaLogin) Begin(uuid.UUID) (string, error) { return "https://fayda.example/authorize", nil }
func (fakeFaydaLogin) Finish(context.Context, uuid.UUID, string, string) (fayda.Identity, error) {
	return fayda.Identity{}, fayda.ErrUnknownAttempt
}

func identityDeps(store fakeIdentities) *IdentityDeps {
	return &IdentityDeps{Provider: fakeFaydaLogin{}, Store: store, CallbackPath: "/callback", ReturnURL: "http://localhost:5174/organizer/register"}
}

// fakeOrganizerApps pretends to be the applications store for signed-in accounts.
type fakeOrganizerApps struct {
	created   *gen.CreateApplicationParams // nil = CreateFor was never called
	createdBy uuid.UUID
	added     *applications.NewDocument // nil = AddDocumentFor was never called
	err       error
}

func (f *fakeOrganizerApps) LatestFor(_ context.Context, userID uuid.UUID) (gen.OrganizerApplication, error) {
	now := time.Now()
	switch userID {
	case applicantUser.ID:
		return gen.OrganizerApplication{Ref: "APP-TEST22", Status: "pending", FullName: "Sara Tesfaye", Answers: []byte("{}"), SubmittedAt: now, UpdatedAt: now}, nil
	case organizerUser.ID:
		return gen.OrganizerApplication{ID: approvedAppID, Ref: "APP-APPRVD", Status: "approved", FullName: "Meron Haile", Answers: []byte("{}"), SubmittedAt: now, UpdatedAt: now}, nil
	}
	return gen.OrganizerApplication{}, applications.ErrNotFound
}

func (f *fakeOrganizerApps) CreateFor(_ context.Context, userID uuid.UUID, in gen.CreateApplicationParams) (gen.OrganizerApplication, error) {
	if f.err != nil {
		return gen.OrganizerApplication{}, f.err
	}
	f.created, f.createdBy = &in, userID
	now := time.Now()
	return gen.OrganizerApplication{Ref: "APP-NEW222", Status: "pending", Answers: []byte("{}"), SubmittedAt: now, UpdatedAt: now}, nil
}

func (f *fakeOrganizerApps) Resubmit(context.Context, uuid.UUID, gen.CreateApplicationParams, string) (gen.OrganizerApplication, error) {
	return gen.OrganizerApplication{}, applications.ErrNotResubmittable
}

func (f *fakeOrganizerApps) AddDocumentFor(_ context.Context, _ uuid.UUID, _ string, d applications.NewDocument) (gen.InsertApplicationDocumentRow, string, error) {
	if f.err != nil {
		return gen.InsertApplicationDocumentRow{}, "", f.err
	}
	f.added = &d
	return gen.InsertApplicationDocumentRow{ID: uuid.New(), DocType: d.DocType, FileName: d.FileName, ContentType: d.ContentType, SizeBytes: d.SizeBytes, UploadedAt: time.Now()}, "", nil
}

func (f *fakeOrganizerApps) ListDocuments(context.Context, string) ([]gen.ListApplicationDocumentsRow, error) {
	return []gen.ListApplicationDocumentsRow{}, nil
}

// devDeps is the base every test builds on: a laptop setup with nothing switched on.
func devDeps(store *fakeStore) Deps {
	return Deps{DB: fakePinger{}, Applications: store, CORSOrigins: []string{"http://localhost:5174"}}
}

// organizerDeps adds the fake login, the fake applications store and a verified person.
func organizerDeps(f *fakeOrganizerApps) Deps {
	d := devDeps(&fakeStore{})
	d.Accounts = &staffAccounts{}
	d.OrganizerApps = f
	d.Identity = identityDeps(fakeIdentities{phone: "0922334455"})
	return d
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

// jsonReq builds a JSON request. ticket "" = not signed in.
func jsonReq(t *testing.T, method, path, ticket string, body any) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if ticket != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: ticket})
	}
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

// validBody returns a FRESH valid application each time, so tests can change it freely.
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
	}
}

const applyPath = "/organizer/application"

func TestSubmitApplication(t *testing.T) {
	f := &fakeOrganizerApps{}
	rec := serve(t, organizerDeps(f), jsonReq(t, http.MethodPost, applyPath, "customer-ticket", validBody()))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	app, _ := decode(t, rec)["application"].(map[string]any)
	if app["ref"] != "APP-NEW222" || app["status"] != "pending" {
		t.Errorf("application = %v", app)
	}
	if f.created == nil {
		t.Fatal("the store was not called")
	}
	if f.createdBy != abebe.ID {
		t.Errorf("owner = %v: the application must belong to the signed-in account", f.createdBy)
	}
	if f.created.Email != "abebe@example.com" {
		t.Errorf("email not normalised: %q", f.created.Email)
	}
	// The person comes from Fayda, whatever phone the browser typed.
	if f.created.FullName != "Abebe From Fayda" || f.created.FaydaSub != "fayda-sub-1" || f.created.Phone != "+251922334455" {
		t.Errorf("identity did not come from Fayda: %q %q %q", f.created.FullName, f.created.FaydaSub, f.created.Phone)
	}
	if f.created.Ref != "" {
		t.Errorf("the handler must not choose the ref, got %q", f.created.Ref)
	}
	if f.created.FaydaVerifiedAt.IsZero() || f.created.AgreedAccurateAt.IsZero() {
		t.Error("the server must set the timestamps")
	}
}

func TestApplyingNeedsFayda(t *testing.T) {
	f := &fakeOrganizerApps{}
	deps := organizerDeps(f)
	deps.Identity = identityDeps(fakeIdentities{missing: true})
	rec := serve(t, deps, jsonReq(t, http.MethodPost, applyPath, "customer-ticket", validBody()))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (body %s)", rec.Code, rec.Body)
	}
	if fields, _ := decode(t, rec)["fields"].(map[string]any); fields["identity"] == nil {
		t.Errorf("fields = %v, want identity", fields)
	}
	if f.created != nil {
		t.Error("an unverified application reached the store")
	}
}

func TestTypedPhoneIsOnlyAFallback(t *testing.T) {
	for typed, want := range map[string]int{"0911 234 567": http.StatusCreated, "12345": http.StatusUnprocessableEntity} {
		f := &fakeOrganizerApps{}
		deps := organizerDeps(f)
		deps.Identity = identityDeps(fakeIdentities{}) // Fayda gave no phone
		body := validBody()
		body["phone"] = typed
		rec := serve(t, deps, jsonReq(t, http.MethodPost, applyPath, "customer-ticket", body))
		if rec.Code != want {
			t.Errorf("phone %q: status = %d, want %d (body %s)", typed, rec.Code, want, rec.Body)
		}
	}
}

func TestIdentityStart(t *testing.T) {
	deps := organizerDeps(&fakeOrganizerApps{})
	rec := serve(t, deps, jsonReq(t, http.MethodGet, "/organizer/identity/start", "customer-ticket", nil))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://fayda.example/authorize" {
		t.Errorf("status = %d, location = %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = serve(t, deps, jsonReq(t, http.MethodGet, "/organizer/identity/start", "", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("not signed in: status = %d, want 401", rec.Code)
	}
}

func TestApplyingNeedsAnAccount(t *testing.T) {
	f := &fakeOrganizerApps{}
	for _, ticket := range []string{"", "made-up-ticket"} {
		rec := serve(t, organizerDeps(f), jsonReq(t, http.MethodPost, applyPath, ticket, validBody()))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("ticket %q: status = %d, want 401", ticket, rec.Code)
		}
	}
	if f.created != nil {
		t.Error("an anonymous application reached the store")
	}
}

func TestSubmitApplicationValidation(t *testing.T) {
	cases := []struct {
		name  string
		field string
		edit  func(b map[string]any)
	}{
		{"bad email", "email", func(b map[string]any) { b["email"] = "not-an-email" }},
		{"unknown organizer type", "organizerType", func(b map[string]any) { b["organizerType"] = "pirate" }},
		{"company without name", "orgName", func(b map[string]any) { delete(b, "orgName") }},
		{"no event kinds", "eventKinds", func(b map[string]any) { b["eventKinds"] = []string{} }},
		{"other without text", "otherKind", func(b map[string]any) { b["eventKinds"] = []string{"other"} }},
		{"not agreed", "agreedAccurate", func(b map[string]any) { b["agreedAccurate"] = false }},
		{"city too long", "city", func(b map[string]any) { b["city"] = strings.Repeat("x", 101) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeOrganizerApps{}
			body := validBody()
			tc.edit(body)

			rec := serve(t, organizerDeps(f), jsonReq(t, http.MethodPost, applyPath, "customer-ticket", body))
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422 (body %s)", rec.Code, rec.Body)
			}
			fields, _ := decode(t, rec)["fields"].(map[string]any)
			if fields[tc.field] == nil {
				t.Errorf("no error for %q, got %v", tc.field, fields)
			}
			if f.created != nil {
				t.Error("invalid input must never reach the database")
			}
		})
	}
}

func TestSubmitApplicationRejectsBadRequests(t *testing.T) {
	sneaky := validBody()
	sneaky["status"] = "approved" // trying to approve yourself

	impostor := validBody()
	impostor["identity"] = map[string]any{"fullName": "Someone Else"} // trying to choose who you are

	huge := validBody()
	huge["city"] = strings.Repeat("x", 70<<10) // 70 KB

	wrongType := jsonReq(t, http.MethodPost, applyPath, "customer-ticket", validBody())
	wrongType.Header.Set("Content-Type", "text/plain")

	broken := httptest.NewRequest(http.MethodPost, applyPath, strings.NewReader(`{"email":`))
	broken.Header.Set("Content-Type", "application/json")
	broken.AddCookie(&http.Cookie{Name: sessionCookie, Value: "customer-ticket"})

	cases := []struct {
		name string
		req  *http.Request
		want int
	}{
		{"status smuggled in", jsonReq(t, http.MethodPost, applyPath, "customer-ticket", sneaky), http.StatusBadRequest},
		{"identity smuggled in", jsonReq(t, http.MethodPost, applyPath, "customer-ticket", impostor), http.StatusBadRequest},
		{"broken JSON", broken, http.StatusBadRequest},
		{"wrong content type", wrongType, http.StatusUnsupportedMediaType},
		{"body too large", jsonReq(t, http.MethodPost, applyPath, "customer-ticket", huge), http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeOrganizerApps{}
			rec := serve(t, organizerDeps(f), tc.req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
			if f.created != nil {
				t.Error("a rejected request must never reach the database")
			}
		})
	}
}

func TestApplicationRules(t *testing.T) {
	cases := []struct {
		name, method, ticket string
		storeErr             error
		faydaOff             bool
		want                 int
	}{
		{"one application at a time", http.MethodPost, "customer-ticket", applications.ErrAlreadyApplied, false, http.StatusConflict},
		{"resubmit only when changes were requested", http.MethodPut, "applicant-ticket", nil, false, http.StatusConflict},
		{"no applications while Fayda is off", http.MethodPost, "customer-ticket", nil, true, http.StatusNotImplemented},
		{"store errors stay hidden", http.MethodPost, "customer-ticket", errors.New("dial tcp 127.0.0.1:5432: connection refused"), false, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeOrganizerApps{err: tc.storeErr}
			deps := organizerDeps(f)
			if tc.faydaOff {
				deps.Identity = nil
			}
			rec := serve(t, deps, jsonReq(t, tc.method, applyPath, tc.ticket, validBody()))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
			if strings.Contains(rec.Body.String(), "5432") {
				t.Errorf("response leaks internal details: %s", rec.Body)
			}
		})
	}
}

func TestMyApplication(t *testing.T) {
	cases := []struct {
		name, ticket string
		wantStatus   any // the application's status, or nil when the account has none
	}{
		{"an account that never applied", "customer-ticket", nil},
		{"an applicant", "applicant-ticket", "pending"},
		{"an approved organizer", "organizer-ticket", "approved"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, organizerDeps(&fakeOrganizerApps{}), jsonReq(t, http.MethodGet, applyPath, tc.ticket, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d (body %s)", rec.Code, rec.Body)
			}
			app, _ := decode(t, rec)["application"].(map[string]any)
			if tc.wantStatus == nil && app != nil {
				t.Errorf("application = %v, want none", app)
			}
			if tc.wantStatus != nil && app["status"] != tc.wantStatus {
				t.Errorf("status = %v, want %v", app["status"], tc.wantStatus)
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
			req := httptest.NewRequest(http.MethodOptions, applyPath, nil)
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Access-Control-Request-Method", "POST")
			req.Header.Set("Access-Control-Request-Headers", "content-type")

			rec := serve(t, organizerDeps(&fakeOrganizerApps{}), req)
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
