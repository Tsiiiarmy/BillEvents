package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"billevents/backend/internal/accounts"
)

type fakeAccounts struct{ created *accounts.User }

var abebe = accounts.User{ID: uuid.MustParse("11111111-1111-1111-1111-111111111111"), Name: "Abebe Kebede", Email: "abebe@example.com", Phone: "+251911234567", Role: "customer"}

func (f *fakeAccounts) SignUp(_ context.Context, name, email, phone, _ string) (accounts.User, error) {
	if email == abebe.Email {
		return accounts.User{}, accounts.ErrEmailTaken
	}
	u := accounts.User{ID: uuid.New(), Name: name, Email: email, Phone: phone, Role: "customer"}
	f.created = &u
	return u, nil
}
func (f *fakeAccounts) SignIn(_ context.Context, id, password string) (accounts.User, error) {
	if (id == abebe.Email || id == abebe.Phone) && password == "correct horse" {
		return abebe, nil
	}
	return accounts.User{}, accounts.ErrBadCredentials
}
func (f *fakeAccounts) StartSession(context.Context, uuid.UUID, time.Duration) (string, time.Time, error) {
	return "good-ticket", time.Now().Add(time.Hour), nil
}
func (f *fakeAccounts) UserForSession(_ context.Context, token string) (accounts.User, error) {
	if token == "good-ticket" {
		return abebe, nil
	}
	return accounts.User{}, accounts.ErrNoSession
}
func (f *fakeAccounts) EndSession(context.Context, string) error { return nil }
func (f *fakeAccounts) UpdateProfile(_ context.Context, _ uuid.UUID, name, email, phone string) (accounts.User, error) {
	return accounts.User{ID: abebe.ID, Name: name, Email: email, Phone: phone, Role: "customer"}, nil
}
func (f *fakeAccounts) ChangePassword(context.Context, uuid.UUID, string, string, string) error { return nil }

func authDeps(f *fakeAccounts) Deps {
	d := devDeps(&fakeStore{})
	d.Accounts = f
	return d
}

func authPost(t *testing.T, path string, body any) *http.Request {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:5174") // an allowed website in devDeps
	return req
}

func sessionCookieOf(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			return c
		}
	}
	return nil
}

func TestSignUpSetsASafeCookie(t *testing.T) {
	f := &fakeAccounts{}
	rec := serve(t, authDeps(f), authPost(t, "/auth/signup", map[string]string{
		"name": "Sara Tesfaye", "email": " Sara@Example.com ", "phone": "0922 333 444", "password": "long enough pw",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d (body %s)", rec.Code, rec.Body)
	}
	if f.created.Email != "sara@example.com" || f.created.Phone != "+251922333444" {
		t.Errorf("not normalised: %+v", f.created)
	}
	ck := sessionCookieOf(rec)
	if ck == nil || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" {
		t.Errorf("session cookie = %+v, want HttpOnly, SameSite=Lax, Path=/", ck)
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Errorf("the response mentions a password: %s", rec.Body)
	}
}

func TestSignUpValidation(t *testing.T) {
	cases := []struct {
		name string
		body map[string]string
		want int
	}{
		{"short password", map[string]string{"name": "Sara", "email": "s@example.com", "phone": "0922333444", "password": "short"}, http.StatusUnprocessableEntity},
		{"bad phone", map[string]string{"name": "Sara", "email": "s@example.com", "phone": "12345", "password": "long enough pw"}, http.StatusUnprocessableEntity},
		{"email already used", map[string]string{"name": "Sara", "email": "abebe@example.com", "phone": "0922333444", "password": "long enough pw"}, http.StatusConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(t, authDeps(&fakeAccounts{}), authPost(t, "/auth/signup", tc.body))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
			if sessionCookieOf(rec) != nil {
				t.Error("a failed sign-up must not sign anyone in")
			}
		})
	}
}

func TestSignInGivesTheSameAnswerForEveryFailure(t *testing.T) {
	answers := map[string]bool{}
	for _, body := range []map[string]any{
		{"id": "abebe@example.com", "password": "wrong"},
		{"id": "nobody@example.com", "password": "correct horse"},
	} {
		rec := serve(t, authDeps(&fakeAccounts{}), authPost(t, "/auth/signin", body))
		if rec.Code != http.StatusUnauthorized || sessionCookieOf(rec) != nil {
			t.Fatalf("status = %d, want 401 and no cookie", rec.Code)
		}
		answers[rec.Body.String()] = true
	}
	if len(answers) != 1 {
		t.Errorf("failures differ, which reveals who has an account: %v", answers)
	}
	rec := serve(t, authDeps(&fakeAccounts{}), authPost(t, "/auth/signin", map[string]any{"id": "0911 234 567", "password": "correct horse"}))
	if rec.Code != http.StatusOK || sessionCookieOf(rec) == nil {
		t.Errorf("sign in by phone: status = %d", rec.Code)
	}
}

func TestMeNeedsAValidSession(t *testing.T) {
	cases := []struct {
		name, ticket string
		want         int
	}{
		{"no cookie", "", http.StatusUnauthorized},
		{"made-up ticket", "nonsense", http.StatusUnauthorized},
		{"real ticket", "good-ticket", http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
			if tc.ticket != "" {
				req.AddCookie(&http.Cookie{Name: sessionCookie, Value: tc.ticket})
			}
			rec := serve(t, authDeps(&fakeAccounts{}), req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestRequestsFromOtherWebsitesAreRefused(t *testing.T) {
	req := authPost(t, "/auth/signout", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "good-ticket"})
	if rec := serve(t, authDeps(&fakeAccounts{}), req); rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}