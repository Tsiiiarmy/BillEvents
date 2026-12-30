package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	evgen "billevents/backend/internal/events/gen"
)

// EventAuditStore is what the event audit list needs. The real *events.Store fits.
type EventAuditStore interface {
	ListAllReviews(ctx context.Context, beforeID int64, limit int) ([]evgen.ListAllEventReviewsRow, int64, error)
}

type eventAuditHandlers struct {
	store  EventAuditStore
	logger *slog.Logger
}

// GET /staff/event-audit?before=123&limit=50
// Every action taken on any event, newest first. Read-only.
func (h eventAuditHandlers) list(c *gin.Context) {
	before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
	if err != nil || before < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cursor"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50")) // the store clamps bad values

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, next, err := h.store.ListAllReviews(ctx, before, limit)
	if err != nil {
		h.logger.Error("staff event audit", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		items = append(items, gin.H{
			"id": r.ID, "slug": r.Slug, "title": r.Title, "action": r.Action,
			"fromStatus": r.FromStatus, "toStatus": r.ToStatus, "note": r.Note,
			"reviewer": r.Reviewer, "createdAt": r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"items": items, "nextBefore": next})
}
