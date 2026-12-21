package httpapi

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"billevents/backend/internal/applications"
	"billevents/backend/internal/applications/gen"
	"billevents/backend/internal/storage"
)

// The public fake store learns to issue a token (a method may live in any file of the package).
func (f *fakeStore) IssueUploadToken(context.Context, uuid.UUID) (string, error) {
	return "test-upload-token", nil
}

type fakeDocs struct {
	addErr error
	added  *applications.NewDocument // nil = AddDocument was never called
}

func (f *fakeDocs) AddDocument(_ context.Context, _, _ string, d applications.NewDocument) (gen.InsertApplicationDocumentRow, string, error) {
	if f.addErr != nil {
		return gen.InsertApplicationDocumentRow{}, "", f.addErr
	}
	f.added = &d
	return gen.InsertApplicationDocumentRow{ID: uuid.New(), DocType: d.DocType, FileName: d.FileName, ContentType: d.ContentType, SizeBytes: d.SizeBytes, UploadedAt: time.Now()}, "", nil
}
func (f *fakeDocs) ListDocuments(context.Context, string) ([]gen.ListApplicationDocumentsRow, error) {
	return []gen.ListApplicationDocumentsRow{}, nil
}
func (f *fakeDocs) GetDocument(context.Context, string, uuid.UUID) (gen.GetApplicationDocumentRow, error) {
	return gen.GetApplicationDocumentRow{}, applications.ErrNotFound
}

func docDeps(t *testing.T, f *fakeDocs) Deps {
	t.Helper()
	private, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := staffDeps(&fakeStaff{})
	d.Documents = f
	d.Private = private
	return d
}

func docUpload(t *testing.T, token, docType, name string, data []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("type", docType)
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(data)
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/applications/APP-TEST22/documents", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("X-Upload-Token", token)
	}
	return req
}

func TestDocumentUpload(t *testing.T) {
	pdf := []byte("%PDF-1.4\n1 0 obj\n<< >>\nendobj\ntrailer\n<< >>\n%%EOF\n")
	cases := []struct {
		name    string
		token   string
		docType string
		file    string
		data    []byte
		err     error
		want    int
	}{
		{"a real PDF", "good", "bank", "statement.pdf", pdf, nil, http.StatusCreated},
		{"no token", "", "bank", "statement.pdf", pdf, nil, http.StatusUnauthorized},
		{"wrong token", "bad", "bank", "statement.pdf", pdf, applications.ErrBadToken, http.StatusUnauthorized},
		{"unknown ref looks the same", "x", "bank", "statement.pdf", pdf, applications.ErrNotFound, http.StatusUnauthorized},
		{"a program named like a PDF", "good", "bank", "statement.pdf", []byte("MZ\x90\x00 this is an executable"), nil, http.StatusUnsupportedMediaType},
		{"a strange document type", "good", "../etc", "statement.pdf", pdf, nil, http.StatusUnprocessableEntity},
		{"already decided", "good", "bank", "statement.pdf", pdf, applications.ErrClosed, http.StatusConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeDocs{addErr: tc.err}
			rec := serve(t, docDeps(t, f), docUpload(t, tc.token, tc.docType, tc.file, tc.data))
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
	f := &fakeDocs{}
	pdf := []byte("%PDF-1.4\n%%EOF\n")
	rec := serve(t, docDeps(t, f), docUpload(t, "good", "bank", `..\..\windows\<script>.pdf`, pdf))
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
	for _, path := range []string{
		"/staff/applications/APP-TEST22/documents",
		"/staff/applications/APP-TEST22/documents/" + uuid.NewString(),
	} {
		rec := serve(t, docDeps(t, &fakeDocs{}), httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without the staff key: status = %d, want 401", path, rec.Code)
		}
	}
}