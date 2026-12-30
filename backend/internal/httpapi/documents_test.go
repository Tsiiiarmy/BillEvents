package httpapi

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"billevents/backend/internal/applications"
	"billevents/backend/internal/applications/gen"
	"billevents/backend/internal/storage"
)

// fakeDocs is what staff read documents from.
type fakeDocs struct{}

func (f *fakeDocs) ListDocuments(context.Context, string) ([]gen.ListApplicationDocumentsRow, error) {
	return []gen.ListApplicationDocumentsRow{}, nil
}
func (f *fakeDocs) GetDocument(context.Context, string, uuid.UUID) (gen.GetApplicationDocumentRow, error) {
	return gen.GetApplicationDocumentRow{}, applications.ErrNotFound
}

func privateStore(t *testing.T) *storage.Local {
	t.Helper()
	private, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return private
}

func docUpload(t *testing.T, ticket, docType, name string, data []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("type", docType)
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(data)
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/organizer/application/documents", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if ticket != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: ticket})
	}
	return req
}

var testPDF = []byte("%PDF-1.4\n1 0 obj\n<< >>\nendobj\ntrailer\n<< >>\n%%EOF\n")

func TestDocumentUpload(t *testing.T) {
	cases := []struct {
		name    string
		ticket  string
		docType string
		data    []byte
		err     error
		want    int
	}{
		{"an applicant uploads a real PDF", "applicant-ticket", "bank", testPDF, nil, http.StatusCreated},
		{"not signed in", "", "bank", testPDF, nil, http.StatusUnauthorized},
		{"an account with no application", "customer-ticket", "bank", testPDF, nil, http.StatusNotFound},
		{"a program named like a PDF", "applicant-ticket", "bank", []byte("MZ\x90\x00 this is an executable"), nil, http.StatusUnsupportedMediaType},
		{"a strange document type", "applicant-ticket", "../etc", testPDF, nil, http.StatusUnprocessableEntity},
		{"already decided", "applicant-ticket", "bank", testPDF, applications.ErrClosed, http.StatusConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeOrganizerApps{err: tc.err}
			deps := organizerDeps(f)
			deps.Private = privateStore(t)
			rec := serve(t, deps, docUpload(t, tc.ticket, tc.docType, "statement.pdf", tc.data))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body)
			}
			if (f.added != nil) != (tc.want == http.StatusCreated) {
				t.Errorf("document recorded = %v", f.added != nil)
			}
		})
	}
}

func TestDocumentNameIsOnlyForDisplay(t *testing.T) {
	f := &fakeOrganizerApps{}
	deps := organizerDeps(f)
	deps.Private = privateStore(t)
	rec := serve(t, deps, docUpload(t, "applicant-ticket", "bank", `..\..\windows\<script>.pdf`, testPDF))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d (body %s)", rec.Code, rec.Body)
	}
	if f.added.FileName != "_script_.pdf" {
		t.Errorf("display name = %q, want the path and symbols removed", f.added.FileName)
	}
	if len(f.added.StorageKey) != 36 { // 32 hex characters + ".pdf"
		t.Errorf("storage key = %q, want a name WE generated", f.added.StorageKey)
	}
}

func TestDocumentsAreStaffOnly(t *testing.T) {
	paths := []string{
		"/staff/applications/APP-TEST22/documents",
		"/staff/applications/APP-TEST22/documents/" + uuid.NewString(),
	}
	cases := []struct {
		name, ticket string
		want         int // for the list; opening an unknown document as staff is a 404
	}{
		{"not signed in", "", http.StatusUnauthorized},
		{"the applicant themselves", "applicant-ticket", http.StatusForbidden},
		{"an auditor", "auditor-ticket", http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deps := staffDeps(&fakeStaff{})
			deps.Documents = &fakeDocs{}
			deps.Private = privateStore(t)
			rec := serve(t, deps, staffReq(t, http.MethodGet, paths[0], tc.ticket, nil))
			if rec.Code != tc.want {
				t.Errorf("list: status = %d, want %d", rec.Code, tc.want)
			}
			rec = serve(t, deps, staffReq(t, http.MethodGet, paths[1], tc.ticket, nil))
			if tc.want != http.StatusOK && rec.Code != tc.want {
				t.Errorf("open: status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}
