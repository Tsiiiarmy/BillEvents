package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/applications"
	"billevents/backend/internal/events"
	evgen "billevents/backend/internal/events/gen"
	"billevents/backend/internal/storage"
)

// OrganizerEventStore is what the organizer's event handlers need. *events.Store fits.
type OrganizerEventStore interface {
	CreateDraft(ctx context.Context, owner uuid.UUID, d events.Draft) (evgen.Event, error)
	UpdateDraft(ctx context.Context, owner uuid.UUID, slug string, d events.Draft) (evgen.Event, error)
	ListOwned(ctx context.Context, owner uuid.UUID) ([]evgen.ListOwnedEventsRow, error)
	GetOwned(ctx context.Context, owner uuid.UUID, slug string) (events.StaffDetail, error)
	OrganizerAct(ctx context.Context, owner uuid.UUID, slug, action, actor string) (evgen.Event, error)
	AddImage(ctx context.Context, owner uuid.UUID, slug string, img events.NewImage) (evgen.InsertEventImageRow, error)
	RemoveImage(ctx context.Context, owner uuid.UUID, slug string, imageID uuid.UUID) (string, error)
}

type organizer struct {
	ID   uuid.UUID
	Name string
}

const organizerKey = "organizer"

// requireOrganizer lets a request through only for an APPROVED organizer.
// TEMPORARY: the application ref stands in for a login until accounts exist,
// so in production (allowDev false) these routes answer 501.
func requireOrganizer(apps ApplicationStore, allowDev bool, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !allowDev {
			c.AbortWithStatusJSON(http.StatusNotImplemented, gin.H{"error": "organizer sign-in is not available yet"})
			return
		}
		ref := strings.ToUpper(strings.TrimSpace(c.GetHeader("X-Application-Ref")))
		if !refFormat.MatchString(ref) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
		defer cancel()

		app, err := apps.GetByRef(ctx, ref)
		if errors.Is(err, applications.ErrNotFound) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"}) // 401: who are you?
			return
		}
		if err != nil {
			logger.Error("organizer lookup", "error", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
			return
		}
		if app.Status != "approved" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "only approved organizers can manage events"}) // 403: known, not allowed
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

type organizerEventHandlers struct {
	store  OrganizerEventStore
	media  MediaStore // nil = uploads switched off
	logger *slog.Logger
}

type ticketRequest struct {
	Name        string `json:"name"`
	PriceSantim int64  `json:"priceSantim"`
	Quantity    int    `json:"quantity"`
	Note        string `json:"note"`
}

type eventRequest struct {
	Title       string          `json:"title"`
	Category    string          `json:"category"`
	Description string          `json:"description"`
	Venue       string          `json:"venue"`
	City        string          `json:"city"`
	StartsAt    string          `json:"startsAt"` // RFC 3339, e.g. 2027-01-15T18:00:00+03:00
	EndsAt      string          `json:"endsAt"`   // optional
	MinAge      int             `json:"minAge"`   // 0, 18 or 21
	VideoLink   string          `json:"videoLink"`
	Tickets     []ticketRequest `json:"tickets"`
}

const (
	maxPriceSantim = 10_000_000 * 100 // 10 million birr: a typing mistake, not a ticket
	maxQuantity    = 100_000
)

var (
	notCodeChars = regexp.MustCompile(`[^a-z0-9]+`)
	// Only these sites may be embedded as an event video.
	videoHosts = map[string]bool{
		"www.youtube.com": true, "youtube.com": true, "m.youtube.com": true, "youtu.be": true,
		"vimeo.com": true, "www.vimeo.com": true,
	}
)

// toDraft cleans and checks the request. Pure function: no HTTP, no database.
func (r eventRequest) toDraft(now time.Time) (events.Draft, map[string]string) {
	errs := map[string]string{}
	fail := func(field, msg string) {
		if errs[field] == "" {
			errs[field] = msg
		}
	}
	between := func(field, v string, min, max int) {
		if n := len([]rune(v)); n < min || n > max {
			fail(field, fmt.Sprintf("must be %d to %d characters", min, max))
		}
	}

	d := events.Draft{
		Title: strings.TrimSpace(r.Title), Category: strings.TrimSpace(r.Category),
		Description: strings.TrimSpace(r.Description), Venue: strings.TrimSpace(r.Venue), City: strings.TrimSpace(r.City),
		MinAge: int32(r.MinAge),
	}
	between("title", d.Title, 3, 120)
	if !events.Categories[d.Category] {
		fail("category", "choose a valid category")
	}
	between("description", d.Description, 50, 5000) // buyers decide from this
	between("venue", d.Venue, 2, 120)
	between("city", d.City, 2, 100)
	if r.MinAge != 0 && r.MinAge != 18 && r.MinAge != 21 {
		fail("minAge", "choose all ages, 18+ or 21+")
	}

	start, err := time.Parse(time.RFC3339, r.StartsAt)
	switch {
	case err != nil:
		fail("startsAt", "choose a date and time")
	case start.Before(now.Add(time.Hour)):
		fail("startsAt", "must be at least one hour from now")
	case start.After(now.AddDate(2, 0, 0)):
		fail("startsAt", "must be within two years")
	}
	d.StartsAt = start.UTC()

	if r.EndsAt != "" {
		end, err := time.Parse(time.RFC3339, r.EndsAt)
		switch {
		case err != nil:
			fail("endsAt", "choose a valid end time")
		case !end.After(start):
			fail("endsAt", "must be after the start")
		case end.After(start.AddDate(0, 0, 14)):
			fail("endsAt", "must be within 14 days of the start")
		default:
			end = end.UTC()
			d.EndsAt = &end
		}
	}

	if link := strings.TrimSpace(r.VideoLink); link != "" {
		u, err := url.Parse(link)
		if err != nil || u.Scheme != "https" || !videoHosts[strings.ToLower(u.Host)] || len(link) > 300 {
			fail("videoLink", "use a YouTube or Vimeo link that starts with https://")
		} else {
			d.VideoLink = &link
		}
	}

	if len(r.Tickets) == 0 {
		fail("tickets", "add at least one ticket type")
	}
	if len(r.Tickets) > 10 {
		fail("tickets", "at most 10 ticket types")
	}
	codes := map[string]bool{}
	for i, tk := range r.Tickets {
		if i >= 10 {
			break
		}
		field := fmt.Sprintf("tickets.%d", i)
		name, note := strings.TrimSpace(tk.Name), strings.TrimSpace(tk.Note)
		between(field+".name", name, 1, 60)
		maxLen(fail, field+".note", note, 120)
		if tk.PriceSantim < 0 || tk.PriceSantim > maxPriceSantim {
			fail(field+".priceSantim", "must be between 0 and 10,000,000 birr")
		}
		if tk.Quantity < 1 || tk.Quantity > maxQuantity {
			fail(field+".quantity", "must be between 1 and 100,000")
		}
		code := strings.Trim(notCodeChars.ReplaceAllString(strings.ToLower(name), "_"), "_")
		if code == "" || len(code) > 40 {
			code = fmt.Sprintf("tier_%d", i+1)
		}
		if codes[code] {
			fail(field+".name", "two ticket types have the same name")
		}
		codes[code] = true
		d.Tiers = append(d.Tiers, events.DraftTier{
			Code: code, Name: name, Note: note, PriceSantim: tk.PriceSantim, Quantity: int32(tk.Quantity),
		})
	}

	if len(errs) > 0 {
		return events.Draft{}, errs
	}
	return d, nil
}

func (h organizerEventHandlers) me(c *gin.Context) organizer { return c.MustGet(organizerKey).(organizer) }

// answer turns a store error into the right status code. It reports whether it handled one.
func (h organizerEventHandlers) answer(c *gin.Context, what string, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, events.ErrNotFound), errors.Is(err, events.ErrUnknownAction):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, events.ErrNotAllowed):
		c.JSON(http.StatusConflict, gin.H{"error": "this is not possible in the event's current status"})
	case errors.Is(err, events.ErrTooManyImages):
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("an event can have at most %d photos", events.MaxImages)})
	default:
		h.logger.Error(what, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
	return true
}

// read decodes and checks the body; on a problem it answers and returns false.
func (h organizerEventHandlers) read(c *gin.Context) (events.Draft, bool) {
	var req eventRequest
	if !decodeJSON(c, &req) {
		return events.Draft{}, false
	}
	d, fields := req.toDraft(time.Now().UTC())
	if len(fields) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": fields})
		return events.Draft{}, false
	}
	return d, true
}

func eventSummary(slug, status string, featured bool, updatedAt time.Time) gin.H {
	return gin.H{"id": slug, "status": status, "featured": featured, "updatedAt": updatedAt.UTC().Format(time.RFC3339)}
}

// GET /organizer/events
func (h organizerEventHandlers) list(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, err := h.store.ListOwned(ctx, h.me(c).ID)
	if h.answer(c, "list owned events", err) {
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, e := range rows {
		items = append(items, gin.H{
			"id": e.Slug, "title": e.Title, "category": e.Category, "venue": e.Venue, "city": e.City,
			"startsAt": e.StartsAt.UTC().Format(time.RFC3339), "status": e.Status, "featured": e.Featured,
			"updatedAt": e.UpdatedAt.UTC().Format(time.RFC3339), "imageUrl": mediaURL(e.CoverKey),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// POST /organizer/events
func (h organizerEventHandlers) create(c *gin.Context) {
	d, ok := h.read(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	ev, err := h.store.CreateDraft(ctx, h.me(c).ID, d)
	if h.answer(c, "create event", err) {
		return
	}
	c.Header("Location", "/organizer/events/"+ev.Slug)
	c.JSON(http.StatusCreated, eventSummary(ev.Slug, ev.Status, ev.Featured, ev.UpdatedAt))
}

// GET /organizer/events/:slug
func (h organizerEventHandlers) get(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	d, err := h.store.GetOwned(ctx, h.me(c).ID, c.Param("slug"))
	if h.answer(c, "get owned event", err) {
		return
	}
	tickets := make([]gin.H, 0, len(d.Tiers))
	for _, t := range d.Tiers {
		tickets = append(tickets, gin.H{"id": t.Code, "name": t.Name, "priceSantim": t.PriceSantim, "note": t.Note, "quantity": t.Quantity})
	}
	e := d.Event
	out := gin.H{
		"id": e.Slug, "title": e.Title, "category": e.Category, "description": e.Description,
		"venue": e.Venue, "city": e.City, "startsAt": e.StartsAt.UTC().Format(time.RFC3339),
		"endsAt": timeOrNil(e.EndsAt), "minAge": e.MinAge, "videoLink": e.VideoLink,
		"status": e.Status, "featured": e.Featured, "updatedAt": e.UpdatedAt.UTC().Format(time.RFC3339),
		"tickets": tickets, "images": imageViews(d.Images), "maxImages": events.MaxImages,
	}
	// The organizer sees the reason for the latest staff action, never the staff member's name.
	if len(d.History) > 0 && d.History[0].Note != nil {
		out["reviewNote"] = *d.History[0].Note
	}
	c.JSON(http.StatusOK, out)
}

// PUT /organizer/events/:slug
func (h organizerEventHandlers) update(c *gin.Context) {
	d, ok := h.read(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	ev, err := h.store.UpdateDraft(ctx, h.me(c).ID, c.Param("slug"), d)
	if h.answer(c, "update event", err) {
		return
	}
	c.JSON(http.StatusOK, eventSummary(ev.Slug, ev.Status, ev.Featured, ev.UpdatedAt))
}

// POST /organizer/events/:slug/:action   (submit | publish)
func (h organizerEventHandlers) act(c *gin.Context) {
	me := h.me(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	ev, err := h.store.OrganizerAct(ctx, me.ID, c.Param("slug"), c.Param("action"), me.Name+" (organizer)")
	if h.answer(c, "organizer event action", err) {
		return
	}
	c.JSON(http.StatusOK, eventSummary(ev.Slug, ev.Status, ev.Featured, ev.UpdatedAt))
}

// POST /organizer/events/:slug/images   (multipart form, field "file")
func (h organizerEventHandlers) addImage(c *gin.Context) {
	if h.media == nil {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "photo upload is not available"})
		return
	}
	img, status, msg := readImage(c)
	if status != 0 {
		c.JSON(status, gin.H{"error": msg})
		return
	}

	key := storage.NewKey(img.ext) // OUR name; the organizer's file name is never used
	if err := h.media.Save(key, bytes.NewReader(img.data)); err != nil {
		h.logger.Error("save photo", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	row, err := h.store.AddImage(ctx, h.me(c).ID, c.Param("slug"), events.NewImage{
		StorageKey: key, ContentType: img.contentType, SizeBytes: int64(len(img.data)),
		Width: int32(img.width), Height: int32(img.height),
	})
	if err != nil {
		_ = h.media.Delete(key) // the database said no: don't keep a file nobody points to
		h.answer(c, "add event photo", err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": row.ID, "url": "/media/" + row.StorageKey})
}

// DELETE /organizer/events/:slug/images/:id
func (h organizerEventHandlers) removeImage(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	key, err := h.store.RemoveImage(ctx, h.me(c).ID, c.Param("slug"), id)
	if h.answer(c, "remove event photo", err) {
		return
	}
	if h.media != nil {
		if err := h.media.Delete(key); err != nil {
			h.logger.Error("delete photo file", "error", err, "key", key) // the row is gone; the file is only wasted space
		}
	}
	c.Status(http.StatusNoContent)
}