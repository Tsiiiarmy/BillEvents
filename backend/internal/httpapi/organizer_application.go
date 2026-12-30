package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/applications"
	"billevents/backend/internal/applications/gen"
	"billevents/backend/internal/storage"
)

// OrganizerAppStore is what a signed-in applicant needs. *applications.Store fits.
type OrganizerAppStore interface {
	LatestFor(ctx context.Context, userID uuid.UUID) (gen.OrganizerApplication, error)
	CreateFor(ctx context.Context, userID uuid.UUID, in gen.CreateApplicationParams) (gen.OrganizerApplication, error)
	Resubmit(ctx context.Context, userID uuid.UUID, in gen.CreateApplicationParams, actor string) (gen.OrganizerApplication, error)
	AddDocumentFor(ctx context.Context, userID uuid.UUID, ref string, d applications.NewDocument) (gen.InsertApplicationDocumentRow, string, error)
	ListDocuments(ctx context.Context, ref string) ([]gen.ListApplicationDocumentsRow, error)
}

type organizerAppHandlers struct {
	store    OrganizerAppStore
	private  MediaStore // nil = document upload switched off
	logger   *slog.Logger
	identity IdentityStore // what Fayda said. nil = Fayda is off
}

// requireApprovedOrganizer lets event routes through only for an account whose
// application the BillEvents team has approved. It runs after requireUser.
func requireApprovedOrganizer(store OrganizerAppStore, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		me, _ := currentUser(c)
		ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
		defer cancel()

		app, err := store.LatestFor(ctx, me.ID)
		if errors.Is(err, applications.ErrNotFound) || (err == nil && app.Status != "approved") {
			// 403: we know exactly who you are, and you may not (yet).
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "only approved organizers can manage events"})
			return
		}
		if err != nil {
			logger.Error("organizer lookup", "error", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
			return
		}
		name := app.FullName
		if app.OrgName != nil && *app.OrgName != "" {
			name = *app.OrgName
		}
		c.Set(organizerKey, organizer{ID: app.ID, Name: name})
		c.Next()
	}
}

// ownerView is what an applicant sees of their OWN application: the status, the team's
// message, their answers (to pre-fill a resubmission) and which documents arrived.
func ownerView(a gen.OrganizerApplication, docs []gen.ListApplicationDocumentsRow) gin.H {
	v := statusView(a)
	v["answers"] = gin.H{
		"eventKinds": a.EventKinds, "otherKind": a.OtherKind, "eventSize": a.EventSize,
		"email": a.Email, "phone": a.Phone, "organizerType": a.OrganizerType,
		"orgName": a.OrgName, "merchantId": a.MerchantID, "city": a.City,
		"answers": json.RawMessage(a.Answers),
	}
	items := make([]gin.H, 0, len(docs))
	for _, d := range docs {
		items = append(items, docView(d.ID, d.DocType, d.FileName, d.ContentType, d.SizeBytes, d.UploadedAt))
	}
	v["documents"] = items
	return v
}

func (h organizerAppHandlers) fail(c *gin.Context, what string, err error) {
	h.logger.Error(what, "error", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
}

// read decodes and checks the form. On a problem it answers and returns false.
func (h organizerAppHandlers) read(c *gin.Context) (gen.CreateApplicationParams, bool) {
	// Identity must come from Fayda. Until it's connected, this only works on a laptop.
	if h.identity == nil {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "identity verification is not available yet"})
		return gen.CreateApplicationParams{}, false
	}
	var req createApplicationRequest
	if !decodeJSON(c, &req) {
		return gen.CreateApplicationParams{}, false
	}
	who, ok := h.verifiedPerson(c) // from OUR database, never from the browser
	if !ok {
		return gen.CreateApplicationParams{}, false
	}
	params, fields := req.toParams(time.Now().UTC(), who)
	if len(fields) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": fields})
		return gen.CreateApplicationParams{}, false
	}
	return params, true
}

// GET /organizer/application
func (h organizerAppHandlers) mine(c *gin.Context) {
	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	app, err := h.store.LatestFor(ctx, me.ID)
	if errors.Is(err, applications.ErrNotFound) {
		c.JSON(http.StatusOK, gin.H{"application": nil}) // not an error: this account simply hasn't applied
		return
	}
	if err != nil {
		h.fail(c, "my application", err)
		return
	}
	docs, err := h.store.ListDocuments(ctx, app.Ref)
	if err != nil {
		h.fail(c, "my documents", err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"application": ownerView(app, docs)})
}

// POST /organizer/application
func (h organizerAppHandlers) submit(c *gin.Context) {
	params, ok := h.read(c)
	if !ok {
		return
	}
	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	app, err := h.store.CreateFor(ctx, me.ID, params)
	if errors.Is(err, applications.ErrAlreadyApplied) {
		c.JSON(http.StatusConflict, gin.H{"error": "this account already has an application"})
		return
	}
	if err != nil {
		h.fail(c, "submit application", err)
		return
	}
	h.logger.Info("application submitted", "ref", app.Ref, "user", me.ID)
	c.JSON(http.StatusCreated, gin.H{"application": ownerView(app, nil)})
}

// PUT /organizer/application   (after the team asked for changes)
func (h organizerAppHandlers) resubmit(c *gin.Context) {
	params, ok := h.read(c)
	if !ok {
		return
	}
	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	app, err := h.store.Resubmit(ctx, me.ID, params, me.Name+" (applicant)")
	switch {
	case errors.Is(err, applications.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	case errors.Is(err, applications.ErrNotResubmittable):
		c.JSON(http.StatusConflict, gin.H{"error": "this application is not waiting for changes"})
		return
	case err != nil:
		h.fail(c, "resubmit application", err)
		return
	}
	docs, err := h.store.ListDocuments(ctx, app.Ref)
	if err != nil {
		h.fail(c, "my documents", err)
		return
	}
	h.logger.Info("application resubmitted", "ref", app.Ref, "user", me.ID)
	c.JSON(http.StatusOK, gin.H{"application": ownerView(app, docs)})
}

// POST /organizer/application/documents   (multipart: "type" + "file")
func (h organizerAppHandlers) upload(c *gin.Context) {
	if h.private == nil {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "document upload is not available"})
		return
	}
	doc, status, problem := readDocument(c)
	if status != 0 {
		c.JSON(status, problem)
		return
	}
	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	app, err := h.store.LatestFor(ctx, me.ID)
	if errors.Is(err, applications.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "submit your application before adding documents"})
		return
	}
	if err != nil {
		h.fail(c, "my application", err)
		return
	}

	key := storage.NewKey(doc.ext) // OUR name; the applicant's file name is never used on disk
	if err := h.private.Save(key, bytes.NewReader(doc.data)); err != nil {
		if !answerUnsafe(c, err) {
			h.fail(c, "save document", err)
		}
		return
	}

	// Scanning takes time: give the database step a fresh deadline.
	ctx, cancel = context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()
	row, replaced, err := h.store.AddDocumentFor(ctx, me.ID, app.Ref, applications.NewDocument{
		DocType: doc.docType, FileName: doc.fileName, ContentType: doc.kind,
		SizeBytes: int64(len(doc.data)), StorageKey: key,
	})
	if err != nil {
		_ = h.private.Delete(key) // the database said no: keep no file nobody points to
		switch {
		case errors.Is(err, applications.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		case errors.Is(err, applications.ErrClosed):
			c.JSON(http.StatusConflict, gin.H{"error": "this application no longer accepts documents"})
		default:
			h.fail(c, "add document", err)
		}
		return
	}
	if replaced != "" {
		if err := h.private.Delete(replaced); err != nil {
			h.logger.Error("delete replaced document", "error", err, "key", replaced)
		}
	}
	// Log THAT a document arrived, never its name or contents.
	h.logger.Info("document uploaded", "ref", app.Ref, "type", doc.docType, "bytes", len(doc.data))
	c.JSON(http.StatusCreated, docView(row.ID, row.DocType, row.FileName, row.ContentType, row.SizeBytes, row.UploadedAt))
}
