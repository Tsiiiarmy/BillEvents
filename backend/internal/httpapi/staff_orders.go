package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/orders"
	ordgen "billevents/backend/internal/orders/gen"
)

// StaffOrderStore is what the back office order screens need. *orders.Store fits.
type StaffOrderStore interface {
	StaffList(ctx context.Context, f orders.StaffFilter) ([]ordgen.StaffListOrdersRow, error)
	StaffStats(ctx context.Context) (ordgen.StaffOrderStatsRow, error)
	StaffGet(ctx context.Context, ref string) (orders.StaffDetail, error)
	StaffGateEvents(ctx context.Context) ([]ordgen.StaffGateEventsRow, error)
	StaffRecentScans(ctx context.Context) ([]ordgen.StaffRecentScansRow, error)
	StaffOrganizers(ctx context.Context) ([]ordgen.StaffOrganizersRow, error)
}

type staffOrderHandlers struct {
	store  StaffOrderStore
	logger *slog.Logger
}

var orderStatuses = map[string]bool{"pending": true, "paid": true, "failed": true, "cancelled": true, "expired": true}

// A bookmark is "time|id", wrapped so nobody treats it as something to edit.
func encodeBookmark(at time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(at.UnixNano(), 10) + "|" + id.String()))
}

func decodeBookmark(s string) (*orders.Bookmark, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	nanos, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return nil, false
	}
	n, err := strconv.ParseInt(nanos, 10, 64)
	if err != nil {
		return nil, false
	}
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, false
	}
	return &orders.Bookmark{At: time.Unix(0, n).UTC(), ID: uid}, true
}

// maskCode shows only the last block: enough to tell tickets apart on a call,
// not enough to type at a door. "4JTN-9QKD-2MR7" → "••••-••••-2MR7"
func maskCode(code string) string {
	if len(code) != 14 {
		return "••••"
	}
	return "••••-••••-" + code[10:]
}

// GET /staff/order-stats
func (h staffOrderHandlers) stats(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	st, err := h.store.StaffStats(ctx)
	if err != nil {
		h.logger.Error("staff order stats", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"paidOrders": st.PaidOrders, "openHolds": st.OpenHolds,
		"paidSantim": st.PaidSantim, "feeSantim": st.FeeSantim,
		"ticketsIssued": st.TicketsIssued, "ticketsUsed": st.TicketsUsed,
	})
}

// GET /staff/orders?status=paid&q=abebe&limit=25&cursor=...
func (h staffOrderHandlers) list(c *gin.Context) {
	f := orders.StaffFilter{Status: c.Query("status"), Query: c.Query("q"), Limit: 25}
	if f.Status != "" && !orderStatuses[f.Status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unknown status"})
		return
	}
	if len(f.Query) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "search is too long"})
		return
	}
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be 1 to 100"})
			return
		}
		f.Limit = n
	}
	if raw := c.Query("cursor"); raw != "" {
		b, ok := decodeBookmark(raw)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cursor"})
			return
		}
		f.After = b
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, err := h.store.StaffList(ctx, f)
	if err != nil {
		h.logger.Error("staff list orders", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	var next any // null = this was the last page
	if len(rows) > f.Limit {
		rows = rows[:f.Limit]
		last := rows[len(rows)-1]
		next = encodeBookmark(last.CreatedAt, last.ID)
	}
	items := make([]gin.H, 0, len(rows))
	for _, o := range rows {
		items = append(items, gin.H{
			"ref": o.Ref, "status": o.Status, "totalSantim": o.TotalSantim, "ticketCount": o.TicketCount,
			"buyer":     gin.H{"name": o.ContactName, "email": o.ContactEmail},
			"event":     gin.H{"id": o.EventSlug, "title": o.EventTitle},
			"createdAt": o.CreatedAt.UTC().Format(time.RFC3339), "paidAt": timeOrNil(o.PaidAt),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "nextCursor": next})
}

// GET /staff/orders/:ref
func (h staffOrderHandlers) get(c *gin.Context) {
	ref := strings.ToUpper(c.Param("ref"))
	if !orderRefFormat.MatchString(ref) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	d, err := h.store.StaffGet(ctx, ref)
	if errors.Is(err, orders.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		h.logger.Error("staff get order", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	o := d.Order
	items := make([]gin.H, 0, len(d.Items))
	for _, it := range d.Items {
		items = append(items, gin.H{"name": it.TierName, "unitPriceSantim": it.UnitPriceSantim, "quantity": it.Quantity})
	}
	tickets := make([]gin.H, 0, len(d.Tickets))
	for _, t := range d.Tickets {
		// No QR text and no full code: staff can identify a ticket, not use it.
		tickets = append(tickets, gin.H{"code": maskCode(t.Code), "status": t.Status, "tierName": t.TierName, "usedAt": timeOrNil(t.UsedAt)})
	}
	scans := make([]gin.H, 0, len(d.Scans))
	for _, s := range d.Scans {
		scans = append(scans, gin.H{"result": s.Result, "ticket": maskCode(s.Code), "by": s.ScannedBy, "at": s.CreatedAt.UTC().Format(time.RFC3339)})
	}

	c.Header("Cache-Control", "private, no-store") // personal data: no browser or proxy keeps a copy
	c.JSON(http.StatusOK, gin.H{
		"ref": o.Ref, "status": o.Status,
		"subtotalSantim": o.SubtotalSantim, "feeSantim": o.FeeSantim, "totalSantim": o.TotalSantim,
		"paymentMethod": o.PaymentMethod,
		"createdAt":     o.CreatedAt.UTC().Format(time.RFC3339),
		"paidAt":        timeOrNil(o.PaidAt),
		"expiresAt":     o.ExpiresAt.UTC().Format(time.RFC3339),
		"contact":       gin.H{"name": o.ContactName, "email": o.ContactEmail, "phone": o.ContactPhone},
		"account":       gin.H{"name": d.AccountName, "email": d.AccountEmail},
		"event":         gin.H{"id": d.Event.Slug, "title": d.Event.Title, "venue": d.Event.Venue, "city": d.Event.City, "startsAt": d.Event.StartsAt.UTC().Format(time.RFC3339)},
		"items":         items,
		"tickets":       tickets,
		"scans":         scans,
	})
}
