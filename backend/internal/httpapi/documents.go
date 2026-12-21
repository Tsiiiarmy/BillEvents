package httpapi

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/applications"
	"billevents/backend/internal/applications/gen"
	"billevents/backend/internal/storage"
)

// DocumentStore is what the KYC document handlers need. *applications.Store fits.
type DocumentStore interface {
	AddDocument(ctx context.Context, ref, token string, d applications.NewDocument) (gen.InsertApplicationDocumentRow, string, error)
	ListDocuments(ctx context.Context, ref string) ([]gen.ListApplicationDocumentsRow, error)
	GetDocument(ctx context.Context, ref string, id uuid.UUID) (gen.GetApplicationDocumentRow, error)
}

const maxDocumentBytes = 5 << 20 // 5 MB, the same limit the wizard shows

var (
	// Document type ids like "identity" or "bank". TEMPORARY: an exact list arrives
	// with the back office Configuration module.
	docTypeFormat = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)
	unsafeInName  = regexp.MustCompile(`[^\p{L}\p{N} ._-]+`)
	documentKinds = map[string]string{"application/pdf": "pdf", "image/jpeg": "jpg", "image/png": "png"}
)

type documentHandlers struct {
	store   DocumentStore
	private MediaStore // NOT the public media folder
	logger  *slog.Logger
}

// displayName keeps the applicant's file name for staff to read. It is only ever shown,
// never used as a path on our disk.
func displayName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimSpace(unsafeInName.ReplaceAllString(name, "_"))
	if utf8.RuneCountInString(name) > 100 {
		name = string([]rune(name)[:100])
	}
	if name == "" || name == "." {
		return "document"
	}
	return name
}

func docView(id uuid.UUID, docType, fileName, contentType string, size int64, at time.Time) gin.H {
	return gin.H{
		"id": id, "type": docType, "fileName": fileName, "contentType": contentType,
		"sizeBytes": size, "uploadedAt": at.UTC().Format(time.RFC3339),
	}
}

// POST /applications/:ref/documents   (multipart: "type" + "file"; header X-Upload-Token)
func (h documentHandlers) upload(c *gin.Context) {
	ref := strings.ToUpper(c.Param("ref"))
	token := c.GetHeader("X-Upload-Token")
	if !refFormat.MatchString(ref) || token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxDocumentBytes+(1<<20))
	fh, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) || strings.Contains(err.Error(), "too large") {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "the document must be 5 MB or smaller"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "send the document as a form field named \"file\""})
		return
	}
	docType := c.PostForm("type")
	if !docTypeFormat.MatchString(docType) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": gin.H{"type": "not a valid document type"}})
		return
	}
	if fh.Size > maxDocumentBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "the document must be 5 MB or smaller"})
		return
	}
	f, err := fh.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "the document could not be read"})
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxDocumentBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxDocumentBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "the document could not be read"})
		return
	}

	// Judge the BYTES, never the file name or what the browser claims.
	kind := http.DetectContentType(data)
	ext := documentKinds[kind]
	if ext == "" {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "the document must be a PDF, JPG or PNG"})
		return
	}
	if ext != "pdf" {
		if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
			c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "the image could not be read"})
			return
		}
	}

	key := storage.NewKey(ext)
	if err := h.private.Save(key, bytes.NewReader(data)); err != nil {
		h.logger.Error("save document", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	row, replaced, err := h.store.AddDocument(ctx, ref, token, applications.NewDocument{
		DocType: docType, FileName: displayName(fh.Filename), ContentType: kind,
		SizeBytes: int64(len(data)), StorageKey: key,
	})
	if err != nil {
		_ = h.private.Delete(key) // the database said no: keep no file nobody points to
		switch {
		case errors.Is(err, applications.ErrNotFound), errors.Is(err, applications.ErrBadToken):
			// The same answer for both, so nobody can test which refs exist.
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		case errors.Is(err, applications.ErrClosed):
			c.JSON(http.StatusConflict, gin.H{"error": "this application no longer accepts documents"})
		default:
			h.logger.Error("add document", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		}
		return
	}
	if replaced != "" {
		if err := h.private.Delete(replaced); err != nil {
			h.logger.Error("delete replaced document", "error", err, "key", replaced)
		}
	}
	// Log THAT a document arrived, never its name or contents.
	h.logger.Info("document uploaded", "ref", ref, "type", docType, "bytes", len(data))
	c.JSON(http.StatusCreated, docView(row.ID, row.DocType, row.FileName, row.ContentType, row.SizeBytes, row.UploadedAt))
}

// GET /staff/applications/:ref/documents
func (h documentHandlers) list(c *gin.Context) {
	ref := strings.ToUpper(c.Param("ref"))
	if !refFormat.MatchString(ref) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, err := h.store.ListDocuments(ctx, ref)
	if err != nil {
		h.logger.Error("list documents", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, d := range rows {
		items = append(items, docView(d.ID, d.DocType, d.FileName, d.ContentType, d.SizeBytes, d.UploadedAt))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GET /staff/applications/:ref/documents/:id   (the file itself)
func (h documentHandlers) open(c *gin.Context) {
	ref := strings.ToUpper(c.Param("ref"))
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || !refFormat.MatchString(ref) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	doc, err := h.store.GetDocument(ctx, ref, id)
	if errors.Is(err, applications.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		h.logger.Error("get document", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	path, ok := h.private.Path(doc.StorageKey)
	if ok {
		_, statErr := os.Stat(path)
		ok = statErr == nil
	}
	if !ok {
		h.logger.Error("document file is missing", "ref", ref, "key", doc.StorageKey)
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	h.logger.Info("document opened", "ref", ref, "document", id, "staff", strings.TrimSpace(c.GetHeader("X-Staff-Name")))
	c.Header("Content-Type", doc.ContentType)
	c.Header("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": doc.FileName}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store") // never kept by browsers or proxies
	c.File(path)
}