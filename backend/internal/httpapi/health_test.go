package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// newTestRouter builds the real router with a logger that writes nowhere.
func newTestRouter(t *testing.T) http.Handler {
	t.Helper() // if this fails, report the line in the test, not in here
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	r, err := NewRouter(logger)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	return r
}

// send makes a fake request and returns the recorded response.
func send(t *testing.T, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	newTestRouter(t).ServeHTTP(rec, req)
	return rec
}

// readJSON decodes the response body into a map.
func readJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %v (body: %s)", err, rec.Body.String())
	}
	return body
}

func TestHealthReturnsOK(t *testing.T) {
	rec := send(t, http.MethodGet, "/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := readJSON(t, rec)["status"]; got != "ok" {
		t.Errorf("status field = %q, want %q", got, "ok")
	}
}

func TestUnknownRouteReturnsJSON404(t *testing.T) {
	rec := send(t, http.MethodGet, "/nope")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if got := readJSON(t, rec)["error"]; got != "not found" {
		t.Errorf("error field = %q, want %q", got, "not found")
	}
}