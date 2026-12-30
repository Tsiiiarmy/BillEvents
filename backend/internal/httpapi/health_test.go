package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// fakePinger pretends to be the database. err == nil means "database is up".
type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func newTestRouter(t *testing.T, db Pinger) http.Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	r, err := NewRouter(logger, Deps{DB: db})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	return r
}

func send(t *testing.T, db Pinger, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	newTestRouter(t, db).ServeHTTP(rec, req)
	return rec
}

func readJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %v (body: %s)", err, rec.Body.String())
	}
	return body
}

func TestHealthReturnsOK(t *testing.T) {
	rec := send(t, fakePinger{}, http.MethodGet, "/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := readJSON(t, rec)
	if body["status"] != "ok" || body["database"] != "ok" {
		t.Errorf("body = %v, want status ok and database ok", body)
	}
}

func TestHealthReturns503WhenDatabaseDown(t *testing.T) {
	down := fakePinger{err: errors.New("dial tcp 127.0.0.1:5432: connection refused")}
	rec := send(t, down, http.MethodGet, "/health")

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if got := readJSON(t, rec)["database"]; got != "down" {
		t.Errorf("database field = %q, want %q", got, "down")
	}
	// Security: internal details must never reach the caller.
	if strings.Contains(rec.Body.String(), "5432") {
		t.Errorf("response leaks internal details: %s", rec.Body.String())
	}
}

func TestUnknownRouteReturnsJSON404(t *testing.T) {
	rec := send(t, fakePinger{}, http.MethodGet, "/nope")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if got := readJSON(t, rec)["error"]; got != "not found" {
		t.Errorf("error field = %q, want %q", got, "not found")
	}
}

func TestWrongMethodReturnsJSON405(t *testing.T) {
	rec := send(t, fakePinger{}, http.MethodPost, "/health")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
	if got := readJSON(t, rec)["error"]; got != "method not allowed" {
		t.Errorf("error field = %q, want %q", got, "method not allowed")
	}
}
