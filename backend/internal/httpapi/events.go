package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/events"
	evgen "billevents/backend/internal/events/gen"
)

// EventStore is what the public event handlers need. The real *events.Store fits.
type EventStore interface {
	ListPublic(ctx context.Context, f events.Filter, after events.Cursor, limit int) ([]evgen.ListPublicEventsRow, *events.Cursor, error)
	GetPublic(ctx context.Context, slug string) (events.Detail, error)
}

var (
	slugFormat     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	categoryFormat = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)
)

// Browsers and CDNs may reuse a public answer for 30 seconds: thousands of
// visitors, far fewer database queries. Short enough that edits show up quickly.
const publicCache = "public, max-age=30"

type eventHandlers struct {
	store  EventStore
	logger *slog.Logger
}

// GET /events?category=&city=&q=&featured=true&limit=&cursor=
func (h eventHandlers) list(c *gin.Context) {
	fields := gin.H{}
	f := events.Filter{
		Category:     strings.TrimSpace(c.Query("category")),
		City:         strings.TrimSpace(c.Query("city")),
		Search:       strings.TrimSpace(c.Query("q")),
		FeaturedOnly: c.Query("featured") == "true",
	}
	if f.Category != "" && !categoryFormat.MatchString(f.Category) {
		fields["category"] = "not a valid category"
	}
	if utf8.RuneCountInString(f.City) > 100 {
		fields["city"] = "must be at most 100 characters"
	}
	if utf8.RuneCountInString(f.Search) > 80 {
		fields["q"] = "must be at most 80 characters"
	}
	if len(fields) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": fields})
		return
	}
	after, ok := unpackEventCursor(c.Query("cursor"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cursor"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "12")) // the store clamps bad values

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, next, err := h.store.ListPublic(ctx, f, after, limit)
	if err != nil {
		h.logger.Error("list events", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	items := make([]gin.H, 0, len(rows))
	for _, e := range rows {
		items = append(items, gin.H{
			"id": e.Slug, "title": e.Title, "category": e.Category, "venue": e.Venue, "city": e.City,
			"startsAt": e.StartsAt.UTC().Format(time.RFC3339), "imageKey": e.ImageKey,
			"featured": e.Featured, "soldOut": e.Status == "sold_out",
			"priceFromSantim": e.PriceFromSantim,
			"imageUrl":        mediaURL(e.CoverKey),
		})
	}
	c.Header("Cache-Control", publicCache)
	c.JSON(http.StatusOK, gin.H{"items": items, "nextCursor": packEventCursor(next)})
}

// GET /events/:slug
func (h eventHandlers) get(c *gin.Context) {
	slug := c.Param("slug")
	if len(slug) > 80 || !slugFormat.MatchString(slug) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"}) // obviously not a slug: skip the database
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	d, err := h.store.GetPublic(ctx, slug)
	if errors.Is(err, events.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		h.logger.Error("get event", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	tickets := make([]gin.H, 0, len(d.Tiers))
	for _, t := range d.Tiers {
		tickets = append(tickets, gin.H{"id": t.Code, "name": t.Name, "priceSantim": t.PriceSantim, "note": t.Note, "soldOut": t.SoldOut})
	}
	e := d.Event
	c.Header("Cache-Control", publicCache)
	c.JSON(http.StatusOK, gin.H{
		"id": e.Slug, "title": e.Title, "category": e.Category, "description": e.Description,
		"venue": e.Venue, "city": e.City, "startsAt": e.StartsAt.UTC().Format(time.RFC3339),
		"imageKey": e.ImageKey, "featured": e.Featured, "soldOut": e.Status == "sold_out",
		"tickets":  tickets, // no quantities here: stock is not public
		"imageUrl": coverURL(d.Images), "images": imageViews(d.Images),
		"videoLink": e.VideoLink, "endsAt": timeOrNil(e.EndsAt), "minAge": e.MinAge,
	})
}

// The bookmark is an opaque base64 string, like the staff queue's.
func packEventCursor(c *events.Cursor) string {
	if c == nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(c.After.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()))
}

func unpackEventCursor(s string) (events.Cursor, bool) {
	if s == "" {
		return events.Cursor{}, true // first page
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return events.Cursor{}, false
	}
	timePart, idPart, found := strings.Cut(string(b), "|")
	if !found {
		return events.Cursor{}, false
	}
	t, err1 := time.Parse(time.RFC3339Nano, timePart)
	id, err2 := uuid.Parse(idPart)
	if err1 != nil || err2 != nil {
		return events.Cursor{}, false
	}
	return events.Cursor{After: t, ID: id}, true
}
