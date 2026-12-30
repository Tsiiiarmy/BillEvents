package applications

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"billevents/backend/internal/applications/gen"
)

var (
	// ErrClosed: the application was decided; its documents are now frozen.
	ErrClosed = errors.New("application no longer accepts documents")
)

// NewDocument is the checked details of a file that is already in private storage.
type NewDocument struct {
	DocType, FileName, ContentType, StorageKey string
	SizeBytes                                  int64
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
