package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"billevents/backend/internal/events"
	evgen "billevents/backend/internal/events/gen"
)

// StaffEventStore is what the back office event handlers need. *events.Store fits.
type StaffEventStore interface {
	ListAll(ctx context.Context, status string, after events.Cursor, limit int) ([]evgen.ListStaffEventsRow, *events.Cursor, error)
	CountByStatus(ctx context.Context) (map[string]int64, error)
	GetAny(ctx context.Context, slug string) (events.StaffDetail, error)
	Act(ctx context.Context, slug, action string, note *string, reviewer string) (evgen.Event, error)
}

type staffEventHandlers struct {
	store    StaffEventStore
	messages *Messenger // nil = off
	logger   *slog.Logger
}

func (h staffEventHandlers) fail(c *gin.Context, what string, err error) {
	h.logger.Error(what, "error", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
}

// GET /staff/events?status=pending_review&limit=20&cursor=...
func (h staffEventHandlers) list(c *gin.Context) {
	status := c.DefaultQuery("status", "pending_review")
	if !slices.Contains(events.Statuses, status) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": gin.H{"status": "unknown status"}})
		return
	}
	after, ok := unpackEventCursor(c.Query("cursor"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cursor"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, next, err := h.store.ListAll(ctx, status, after, limit)
	if err != nil {
		h.fail(c, "list staff events", err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, e := range rows {
		items = append(items, gin.H{
			"id": e.Slug, "title": e.Title, "category": e.Category, "venue": e.Venue, "city": e.City,
			"startsAt": e.StartsAt.UTC().Format(time.RFC3339), "status": e.Status, "featured": e.Featured,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "nextCursor": packEventCursor(next)})
}

// GET /staff/event-stats
func (h staffEventHandlers) stats(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	counts, err := h.store.CountByStatus(ctx)
	if err != nil {
		h.fail(c, "event stats", err)
		return
	}
	out := gin.H{}
	for _, s := range events.Statuses {
		out[s] = counts[s] // every status is always present; 0 when there are none
	}
	c.JSON(http.StatusOK, gin.H{"events": out})
}

// GET /staff/events/:slug
func (h staffEventHandlers) get(c *gin.Context) {
	slug := c.Param("slug")
	if len(slug) > 80 || !slugFormat.MatchString(slug) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	d, err := h.store.GetAny(ctx, slug)
	if errors.Is(err, events.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		h.fail(c, "staff get event", err)
		return
	}

	tickets := make([]gin.H, 0, len(d.Tiers))
	for _, t := range d.Tiers {
		tickets = append(tickets, gin.H{"id": t.Code, "name": t.Name, "priceSantim": t.PriceSantim, "note": t.Note, "quantity": t.Quantity})
	}
	history := make([]gin.H, 0, len(d.History))
	for _, r := range d.History {
		history = append(history, gin.H{
			"id": r.ID, "action": r.Action, "fromStatus": r.FromStatus, "toStatus": r.ToStatus,
			"note": r.Note, "reviewer": r.Reviewer, "createdAt": r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	e := d.Event
	c.JSON(http.StatusOK, gin.H{
		"id": e.Slug, "title": e.Title, "category": e.Category, "description": e.Description,
		"venue": e.Venue, "city": e.City, "startsAt": e.StartsAt.UTC().Format(time.RFC3339),
		"status": e.Status, "featured": e.Featured, "updatedAt": e.UpdatedAt.UTC().Format(time.RFC3339),
		"tickets": tickets, "history": history,
		"images": imageViews(d.Images), "videoLink": e.VideoLink, "endsAt": timeOrNil(e.EndsAt), "minAge": e.MinAge,
	})
}

type eventActionRequest struct {
	Action string `json:"action"`
	Note   string `json:"note"`
}

// POST /staff/events/:slug/action
func (h staffEventHandlers) act(c *gin.Context) {
	slug := c.Param("slug")
	if len(slug) > 80 || !slugFormat.MatchString(slug) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	var req eventActionRequest
	if !decodeJSON(c, &req) {
		return
	}

	fields := gin.H{}
	reviewer := strings.TrimSpace(c.GetHeader("X-Staff-Name"))
	if reviewer == "" || utf8.RuneCountInString(reviewer) > 80 {
		fields["reviewer"] = "send your name in the X-Staff-Name header"
	}
	note := strings.TrimSpace(req.Note)
	needsNote, known := events.KnownAction(req.Action)
	if !known {
		fields["action"] = "unknown action"
	} else if needsNote && note == "" {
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

	ev, err := h.store.Act(ctx, slug, req.Action, optional(note), reviewer)
	switch {
	case errors.Is(err, events.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	case errors.Is(err, events.ErrNotAllowed):
		c.JSON(http.StatusConflict, gin.H{"error": "this action is not possible in the event's current status"})
		return
	case err != nil:
		h.fail(c, "event action", err)
		return
	}

	h.logger.Info("event action", "slug", slug, "action", req.Action, "status", ev.Status, "reviewer", reviewer)
	h.messages.EventDecided(c.Request.Context(), ev.Slug, ev.Title, ev.Status, note)
	c.JSON(http.StatusOK, gin.H{"id": ev.Slug, "status": ev.Status, "featured": ev.Featured})
}
