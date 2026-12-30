package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/orders"
	"billevents/backend/internal/ratelimit"
)

// GateStore is what the door needs. *orders.Store fits.
type GateStore interface {
	Gate(ctx context.Context, userID uuid.UUID, slug string) (orders.GateSummary, error)
	CheckIn(ctx context.Context, userID uuid.UUID, slug, code string) (orders.ScanResult, error)
	UndoCheckIn(ctx context.Context, userID uuid.UUID, slug, code string) (orders.ScanResult, error)
}

type gateHandlers struct {
	store      GateStore
	signer     *orders.Signer
	logger     *slog.Logger
	perAccount *ratelimit.Limiter // a busy door scans fast; a guessing machine scans faster
}

func newGateHandlers(store GateStore, signer *orders.Signer, logger *slog.Logger) gateHandlers {
	return gateHandlers{store: store, signer: signer, logger: logger, perAccount: ratelimit.New(240, 60)}
}

func (h gateHandlers) fail(c *gin.Context, what string, err error) {
	if errors.Is(err, orders.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	h.logger.Error(what, "error", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
}

func (h gateHandlers) slug(c *gin.Context) (string, bool) {
	slug := c.Param("slug")
	if len(slug) > 80 || !slugFormat.MatchString(slug) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return "", false
	}
	return slug, true
}

func (h gateHandlers) summary(c *gin.Context, ctx context.Context, userID uuid.UUID, slug string) (gin.H, bool) {
	g, err := h.store.Gate(ctx, userID, slug)
	if err != nil {
		h.fail(c, "gate summary", err)
		return nil, false
	}
	return gin.H{"event": gin.H{"id": g.Slug, "title": g.Title}, "checkedIn": g.CheckedIn, "total": g.Total}, true
}

// GET /gate/:slug
func (h gateHandlers) get(c *gin.Context) {
	slug, ok := h.slug(c)
	if !ok {
		return
	}
	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()
	if v, ok := h.summary(c, ctx, me.ID, slug); ok {
		c.JSON(http.StatusOK, v)
	}
}

// code reads what was scanned or typed and returns the ticket code inside it.
//   - a scanned QR ("BE1.code.signature") must carry OUR signature
//   - a code typed by hand (a damaged QR) is accepted as it is: the code itself
//     is 60 random bits, and the rate limit stops anyone trying thousands
func (h gateHandlers) code(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "BE1.") {
		return h.signer.Verify(raw)
	}
	typed := strings.ToUpper(raw)
	return typed, orders.IsTicketCode(typed)
}

func (h gateHandlers) run(c *gin.Context, action func(ctx context.Context, userID uuid.UUID, slug, code string) (orders.ScanResult, error)) {
	slug, ok := h.slug(c)
	if !ok {
		return
	}
	me, _ := currentUser(c)
	if !h.perAccount.Allow(me.ID.String()) {
		tooMany(c)
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if !decodeJSON(c, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	// Whose door is this? Checked before anything about the ticket is revealed.
	view, ok := h.summary(c, ctx, me.ID, slug)
	if !ok {
		return
	}

	code, ok := h.code(req.Code)
	if !ok {
		view["result"] = "invalid" // not a BillEvents ticket, or a forged one. The database was never asked.
		c.JSON(http.StatusOK, view)
		return
	}
	res, err := action(ctx, me.ID, slug, code)
	if err != nil {
		h.fail(c, "gate scan", err)
		return
	}
	if res.Outcome == orders.Admitted || res.Outcome == orders.Undone {
		// The totals just changed: read them again.
		if view, ok = h.summary(c, ctx, me.ID, slug); !ok {
			return
		}
	}
	view["result"] = res.Outcome
	if res.Outcome != orders.Unknown && res.Outcome != orders.WrongEvent {
		view["ticket"] = gin.H{"code": code, "tierName": res.TierName, "holder": res.Holder, "orderRef": res.OrderRef, "usedAt": timeOrNil(res.UsedAt)}
	}
	h.logger.Info("gate scan", "event", slug, "by", me.ID, "result", res.Outcome)
	c.JSON(http.StatusOK, view)
}

// POST /gate/:slug/scan
func (h gateHandlers) scan(c *gin.Context) { h.run(c, h.store.CheckIn) }

// POST /gate/:slug/undo
func (h gateHandlers) undo(c *gin.Context) { h.run(c, h.store.UndoCheckIn) }
