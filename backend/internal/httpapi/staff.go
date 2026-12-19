package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/applications"
	"billevents/backend/internal/applications/gen"
)

// StaffStore is what the back office handlers need. The real *applications.Store fits.
type StaffStore interface {
	ListQueue(ctx context.Context, status string, after applications.Cursor, limit int) ([]gen.ListApplicationQueueRow, *applications.Cursor, error)
	GetByRef(ctx context.Context, ref string) (gen.OrganizerApplication, error)
	Decide(ctx context.Context, ref, decision string, note *string, reviewer string) (gen.OrganizerApplication, error)
	CountByStatus(ctx context.Context) (map[string]int64, error)
	ListReviews(ctx context.Context, ref string, beforeID int64, limit int) ([]gen.ListReviewsRow, int64, error)
}

var (
	queueStatuses = map[string]bool{"pending": true, "changes_required": true, "rejected": true, "approved": true}
	decisions     = map[string]bool{"approved": true, "changes_required": true, "rejected": true}
)

// requireStaffKey lets a request through only with "Authorization: Bearer <key>".
// TEMPORARY until real staff accounts with roles and 2FA.
func requireStaffKey(key string) gin.HandlerFunc {
	want := sha256.Sum256([]byte(key))
	return func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		got := sha256.Sum256([]byte(token))
		// Hash both, then compare in constant time: the reply time reveals nothing about the key.
		if !ok || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Next()
	}
}

type staffHandlers struct {
	store  StaffStore
	logger *slog.Logger
}

// GET /staff/applications?status=pending&limit=20&cursor=...
func (h staffHandlers) list(c *gin.Context) {
	status := c.DefaultQuery("status", "pending")
	if !queueStatuses[status] {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": gin.H{"status": "unknown status"}})
		return
	}
	after, ok := decodeCursor(c.Query("cursor"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cursor"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20")) // the store clamps bad values

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, next, err := h.store.ListQueue(ctx, status, after, limit)
	if err != nil {
		h.logger.Error("list queue", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		items = append(items, gin.H{
			"ref": r.Ref, "fullName": r.FullName, "organizerType": r.OrganizerType,
			"orgName": r.OrgName, "city": r.City, "submittedAt": r.SubmittedAt.UTC().Format(time.RFC3339),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "nextCursor": encodeCursor(next)})
}

// GET /staff/applications/:ref
func (h staffHandlers) get(c *gin.Context) {
	ref := strings.ToUpper(c.Param("ref"))
	if !refFormat.MatchString(ref) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	app, err := h.store.GetByRef(ctx, ref)
	if errors.Is(err, applications.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		h.logger.Error("staff get application", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, staffView(app))
}

type decisionRequest struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
}

// POST /staff/applications/:ref/decision
func (h staffHandlers) decide(c *gin.Context) {
	ref := strings.ToUpper(c.Param("ref"))
	if !refFormat.MatchString(ref) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	var req decisionRequest
	if !decodeJSON(c, &req) {
		return
	}

	fields := gin.H{}
	reviewer := strings.TrimSpace(c.GetHeader("X-Staff-Name"))
	if reviewer == "" || utf8.RuneCountInString(reviewer) > 80 {
		fields["reviewer"] = "send your name in the X-Staff-Name header"
	}
	if !decisions[req.Decision] {
		fields["decision"] = "must be approved, changes_required or rejected"
	}
	note := strings.TrimSpace(req.Note)
	if req.Decision != "approved" && note == "" {
		fields["note"] = "a reason is required, and the organizer will see it"
	}
	if utf8.RuneCountInString(note) > 1000 {
		fields["note"] = "must be at most 1000 characters"
	}
	if len(fields) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": fields})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	app, err := h.store.Decide(ctx, ref, req.Decision, optional(note), reviewer)
	switch {
	case errors.Is(err, applications.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	case errors.Is(err, applications.ErrNotPending):
		c.JSON(http.StatusConflict, gin.H{"error": "this application was already decided"})
		return
	case err != nil:
		h.logger.Error("decide application", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	h.logger.Info("application decided", "ref", ref, "decision", req.Decision, "reviewer", reviewer)
	c.JSON(http.StatusOK, staffView(app))
}

// staffView is the FULL view, for staff only. faydaSub stays internal.
func staffView(a gen.OrganizerApplication) gin.H {
	return gin.H{
		"ref": a.Ref, "status": a.Status,
		"eventKinds": a.EventKinds, "otherKind": a.OtherKind, "eventSize": a.EventSize,
		"email": a.Email, "fullName": a.FullName, "phone": a.Phone,
		"dateOfBirth": dateOrNil(a.DateOfBirth), "idLast4": a.IDLast4,
		"faydaVerifiedAt": a.FaydaVerifiedAt.UTC().Format(time.RFC3339),
		"organizerType": a.OrganizerType, "orgName": a.OrgName, "merchantId": a.MerchantID,
		"city": a.City, "answers": json.RawMessage(a.Answers),
		"reviewNote": a.ReviewNote, "reviewedAt": timeOrNil(a.ReviewedAt),
		"submittedAt": a.SubmittedAt.UTC().Format(time.RFC3339),
		"updatedAt":   a.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func timeOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

func dateOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}

// The cursor is OPAQUE to clients: a base64 string they just send back.
// So we can change what's inside later without breaking anyone.
func encodeCursor(c *applications.Cursor) string {
	if c == nil {
		return ""
	}
	raw := c.After.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(s string) (applications.Cursor, bool) {
	if s == "" {
		return applications.Cursor{}, true // first page
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return applications.Cursor{}, false
	}
	timePart, idPart, found := strings.Cut(string(b), "|")
	if !found {
		return applications.Cursor{}, false
	}
	t, err1 := time.Parse(time.RFC3339Nano, timePart)
	id, err2 := uuid.Parse(idPart)
	if err1 != nil || err2 != nil {
		return applications.Cursor{}, false
	}
	return applications.Cursor{After: t, ID: id}, true
}
// GET /staff/stats
func (h staffHandlers) stats(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	counts, err := h.store.CountByStatus(ctx)
	if err != nil {
		h.logger.Error("staff stats", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	apps := gin.H{}
	for status := range queueStatuses {
		apps[status] = counts[status] // always all four keys; 0 when there are none
	}
	c.JSON(http.StatusOK, gin.H{"applications": apps})
}

// GET /staff/audit?ref=APP-XXXXXX&before=123&limit=50
func (h staffHandlers) audit(c *gin.Context) {
	ref := strings.ToUpper(strings.TrimSpace(c.Query("ref")))
	if ref != "" && !refFormat.MatchString(ref) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": gin.H{"ref": "not a valid application ref"}})
		return
	}
	before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
	if err != nil || before < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cursor"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50")) // the store clamps bad values

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, next, err := h.store.ListReviews(ctx, ref, before, limit)
	if err != nil {
		h.logger.Error("staff audit", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		items = append(items, gin.H{
			"id": r.ID, "ref": r.Ref, "fromStatus": r.FromStatus, "toStatus": r.ToStatus,
			"note": r.Note, "reviewer": r.Reviewer, "createdAt": r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "nextBefore": next})
}