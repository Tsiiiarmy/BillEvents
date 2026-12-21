package applications

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"billevents/backend/internal/applications/gen"
)

var (
	// ErrBadToken: the upload token is missing or wrong.
	ErrBadToken = errors.New("upload token is not valid")
	// ErrClosed: the application was decided; its documents are now frozen.
	ErrClosed = errors.New("application no longer accepts documents")
)

// IssueUploadToken makes the secret an applicant needs to upload documents.
// It returns the token ONCE and stores only its fingerprint.
func (s *Store) IssueUploadToken(ctx context.Context, id uuid.UUID) (string, error) {
	b := make([]byte, 32) // 256 bits: cannot be guessed
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(token))
	if err := s.q.SetUploadTokenHash(ctx, gen.SetUploadTokenHashParams{ID: id, UploadTokenHash: sum[:]}); err != nil {
		return "", fmt.Errorf("issue upload token: %w", err)
	}
	return token, nil
}

// NewDocument is the checked details of a file that is already in private storage.
type NewDocument struct {
	DocType, FileName, ContentType, StorageKey string
	SizeBytes                                  int64
}

// AddDocument records a document. A second upload of the same type replaces the first;
// the replaced file's storage key is returned so the caller can delete that file.
func (s *Store) AddDocument(ctx context.Context, ref, token string, d NewDocument) (gen.InsertApplicationDocumentRow, string, error) {
	none := gen.InsertApplicationDocumentRow{}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return none, "", fmt.Errorf("add document: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	app, err := q.GetApplicationForUpload(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, "", ErrNotFound
	}
	if err != nil {
		return none, "", fmt.Errorf("add document: lock: %w", err)
	}
	// Compare fingerprints in constant time, like the staff key.
	sum := sha256.Sum256([]byte(token))
	if len(app.UploadTokenHash) == 0 || subtle.ConstantTimeCompare(app.UploadTokenHash, sum[:]) != 1 {
		return none, "", ErrBadToken
	}
	if app.Status != "pending" && app.Status != "changes_required" {
		return none, "", ErrClosed
	}

	replaced, err := q.DeleteApplicationDocument(ctx, gen.DeleteApplicationDocumentParams{ApplicationID: app.ID, DocType: d.DocType})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return none, "", fmt.Errorf("add document: replace: %w", err)
	}
	row, err := q.InsertApplicationDocument(ctx, gen.InsertApplicationDocumentParams{
		ApplicationID: app.ID, DocType: d.DocType, FileName: d.FileName,
		ContentType: d.ContentType, SizeBytes: d.SizeBytes, StorageKey: d.StorageKey,
	})
	if err != nil {
		return none, "", fmt.Errorf("add document: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return none, "", fmt.Errorf("add document: commit: %w", err)
	}
	return row, replaced, nil
}

// ListDocuments returns the details of an application's documents. Staff only.
func (s *Store) ListDocuments(ctx context.Context, ref string) ([]gen.ListApplicationDocumentsRow, error) {
	rows, err := s.q.ListApplicationDocuments(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("list documents: %w", err)
	}
	return rows, nil
}

// GetDocument finds where one document is stored. Staff only.
func (s *Store) GetDocument(ctx context.Context, ref string, id uuid.UUID) (gen.GetApplicationDocumentRow, error) {
	row, err := s.q.GetApplicationDocument(ctx, gen.GetApplicationDocumentParams{Ref: ref, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return gen.GetApplicationDocumentRow{}, ErrNotFound
	}
	if err != nil {
		return gen.GetApplicationDocumentRow{}, fmt.Errorf("get document: %w", err)
	}
	return row, nil
}