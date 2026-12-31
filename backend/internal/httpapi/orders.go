package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/orders"
	ordgen "billevents/backend/internal/orders/gen"
	"billevents/backend/internal/ratelimit"
)

// OrderStore is what the checkout handlers need. *orders.Store fits.
type OrderStore interface {
	Create(ctx context.Context, in orders.NewOrder) (orders.Detail, bool, error)
	ConfirmPayment(ctx context.Context, userID uuid.UUID, ref, method string) (orders.Detail, error)
	Cancel(ctx context.Context, userID uuid.UUID, ref string) (orders.Detail, error)
	Get(ctx context.Context, userID uuid.UUID, ref string) (orders.Detail, error)
	List(ctx context.Context, userID uuid.UUID) ([]ordgen.ListOrdersForUserRow, error)
}

var (
	orderRefFormat = regexp.MustCompile(`^BE-[2-9A-HJ-NP-Z]{6}$`)
	keyFormat      = regexp.MustCompile(`^[A-Za-z0-9_-]{8,80}$`)
	paymentMethods = map[string]bool{"telebirr": true, "cbe_birr": true, "bank": true, "card": true}
)

type orderHandlers struct {
	store      OrderStore
	logger     *slog.Logger
	mockPay    bool               // true only on a laptop, until BillPay is connected
	signer     *orders.Signer     // stamps each ticket's QR; nil = no QR text is sent
	perAccount *ratelimit.Limiter // nobody needs to open 30 checkouts a minute
	messages   *Messenger         // nil = off
}

func newOrderHandlers(store OrderStore, logger *slog.Logger, mockPay bool, signer *orders.Signer) orderHandlers {
	return orderHandlers{store: store, logger: logger, mockPay: mockPay, signer: signer, perAccount: ratelimit.New(30, 10)}
}

func (h orderHandlers) view(d orders.Detail) gin.H {
	o := d.Order
	items := make([]gin.H, 0, len(d.Items))
	for _, it := range d.Items {
		items = append(items, gin.H{"name": it.TierName, "unitPriceSantim": it.UnitPriceSantim, "quantity": it.Quantity})
	}
	tickets := make([]gin.H, 0, len(d.Tickets))
	for _, t := range d.Tickets {
		ticket := gin.H{"code": t.Code, "status": t.Status, "tierName": t.TierName, "usedAt": timeOrNil(t.UsedAt)}
		if h.signer != nil {
			ticket["qr"] = h.signer.Token(t.Code) // what the QR code must contain
		}
		tickets = append(tickets, ticket)
	}
	v := gin.H{
		"ref": o.Ref, "status": o.Status,
		"subtotalSantim": o.SubtotalSantim, "feeSantim": o.FeeSantim, "totalSantim": o.TotalSantim,
		"contact":   gin.H{"name": o.ContactName, "email": o.ContactEmail, "phone": o.ContactPhone},
		"event":     gin.H{"id": d.Event.Slug, "title": d.Event.Title, "venue": d.Event.Venue, "city": d.Event.City, "startsAt": d.Event.StartsAt.UTC().Format(time.RFC3339)},
		"items":     items,
		"tickets":   tickets,
		"createdAt": o.CreatedAt.UTC().Format(time.RFC3339),
		"paidAt":    timeOrNil(o.PaidAt), "paymentMethod": o.PaymentMethod,
	}
	if o.Status == "pending" {
		v["expiresAt"] = o.ExpiresAt.UTC().Format(time.RFC3339) // when the hold runs out
	}
	return v
}

func (h orderHandlers) fail(c *gin.Context, what string, err error) {
	switch {
	case errors.Is(err, orders.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, orders.ErrNotPayable):
		c.JSON(http.StatusConflict, gin.H{"error": "this order can no longer be changed"})
	case errors.Is(err, orders.ErrExpired):
		c.JSON(http.StatusConflict, gin.H{"error": "the hold on these tickets ran out. Start again."})
	default:
		h.logger.Error(what, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}

type orderRequest struct {
	EventID string `json:"eventId"` // the event's slug
	Items   []struct {
		TierID   string `json:"tierId"` // the tier's code, e.g. "regular"
		Quantity int    `json:"quantity"`
	} `json:"items"`
	Contact struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Phone string `json:"phone"`
	} `json:"contact"`
	// No prices, no totals: the server works those out itself.
}

// POST /orders   (header Idempotency-Key)
func (h orderHandlers) create(c *gin.Context) {
	me, _ := currentUser(c)
	if !h.perAccount.Allow(me.ID.String()) {
		tooMany(c)
		return
	}
	key := c.GetHeader("Idempotency-Key")
	if !keyFormat.MatchString(key) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "send an Idempotency-Key header: 8 to 80 letters, digits, - or _"})
		return
	}
	var req orderRequest
	if !decodeJSON(c, &req) {
		return
	}

	fields := map[string]string{}
	fail := func(f, m string) {
		if fields[f] == "" {
			fields[f] = m
		}
	}
	name, email, phone := profile(req.Contact.Name, req.Contact.Email, req.Contact.Phone, func(f, m string) { fail("contact."+f, m) })
	if len(req.EventID) > 80 || !slugFormat.MatchString(req.EventID) {
		fail("eventId", "not a valid event")
	}
	if len(req.Items) == 0 || len(req.Items) > 10 {
		fail("items", "choose at least one ticket")
	}
	lines := make([]orders.Line, 0, len(req.Items))
	for _, it := range req.Items {
		if it.Quantity < 1 || it.Quantity > orders.MaxPerTier {
			fail("items", "between 1 and 6 tickets of each type")
		}
		lines = append(lines, orders.Line{TierCode: strings.TrimSpace(it.TierID), Quantity: it.Quantity})
	}
	if len(fields) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": fields})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	d, created, err := h.store.Create(ctx, orders.NewOrder{
		UserID: me.ID, EventSlug: req.EventID, Lines: lines,
		Name: name, Email: email, Phone: phone, Key: key,
	})
	var soldOut *orders.SoldOutError
	switch {
	case errors.As(err, &soldOut):
		c.JSON(http.StatusConflict, gin.H{"error": "not enough tickets left", "soldOut": soldOut.Tier})
		return
	case errors.Is(err, orders.ErrNotOnSale):
		c.JSON(http.StatusConflict, gin.H{"error": "this event is not on sale"})
		return
	case errors.Is(err, orders.ErrUnknownTier), errors.Is(err, orders.ErrBadQuantity):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": gin.H{"items": "choose tickets from this event, 1 to 6 of each type"}})
		return
	case err != nil:
		h.fail(c, "create order", err)
		return
	}

	status := http.StatusOK // a repeated request: here is the order you already have
	if created {
		status = http.StatusCreated
		h.logger.Info("order created", "ref", d.Order.Ref, "user", me.ID, "total_santim", d.Order.TotalSantim)
	}
	c.Header("Location", "/orders/"+d.Order.Ref)
	c.JSON(status, h.view(d))
}

// GET /orders
func (h orderHandlers) list(c *gin.Context) {
	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, err := h.store.List(ctx, me.ID)
	if err != nil {
		h.fail(c, "list orders", err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, o := range rows {
		items = append(items, gin.H{
			"ref": o.Ref, "status": o.Status, "totalSantim": o.TotalSantim, "ticketCount": o.TicketCount,
			"createdAt": o.CreatedAt.UTC().Format(time.RFC3339), "paidAt": timeOrNil(o.PaidAt),
			"event": gin.H{"id": o.EventSlug, "title": o.EventTitle, "venue": o.EventVenue, "city": o.EventCity, "startsAt": o.EventStartsAt.UTC().Format(time.RFC3339)},
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h orderHandlers) ref(c *gin.Context) (string, bool) {
	ref := strings.ToUpper(c.Param("ref"))
	if !orderRefFormat.MatchString(ref) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return "", false
	}
	return ref, true
}

// GET /orders/:ref
func (h orderHandlers) get(c *gin.Context) {
	ref, ok := h.ref(c)
	if !ok {
		return
	}
	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	d, err := h.store.Get(ctx, me.ID, ref)
	if err != nil {
		h.fail(c, "get order", err)
		return
	}
	c.JSON(http.StatusOK, h.view(d))
}

// POST /orders/:ref/pay   SIMULATED. BillPay is not connected: nobody is charged.
// When it is, the browser will be sent to BillPay, and BillPay's confirmation
// (not the browser) will be what marks the order paid.
func (h orderHandlers) pay(c *gin.Context) {
	if !h.mockPay {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "payments are not available yet"})
		return
	}
	ref, ok := h.ref(c)
	if !ok {
		return
	}
	var req struct {
		Method string `json:"method"`
	}
	if !decodeJSON(c, &req) {
		return
	}
	if !paymentMethods[req.Method] {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": gin.H{"method": "choose telebirr, cbe_birr, bank or card"}})
		return
	}
	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	d, err := h.store.ConfirmPayment(ctx, me.ID, ref, req.Method)
	if err != nil {
		h.fail(c, "confirm payment", err)
		return
	}
	h.logger.Info("order paid (simulated)", "ref", ref, "user", me.ID, "tickets", len(d.Tickets))
	h.messages.OrderPaid(c.Request.Context(), d)
	c.JSON(http.StatusOK, h.view(d))
}

// POST /orders/:ref/cancel
func (h orderHandlers) cancel(c *gin.Context) {
	ref, ok := h.ref(c)
	if !ok {
		return
	}
	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	d, err := h.store.Cancel(ctx, me.ID, ref)
	if err != nil {
		h.fail(c, "cancel order", err)
		return
	}
	c.JSON(http.StatusOK, h.view(d))
}
