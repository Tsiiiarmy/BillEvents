package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// These three belong to the same handlers as the order screens: same store, read-only.

func (h staffOrderHandlers) failed(c *gin.Context, what string, err error) {
	h.logger.Error(what, "error", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
}

// GET /staff/gate
func (h staffOrderHandlers) gateEvents(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, err := h.store.StaffGateEvents(ctx)
	if err != nil {
		h.failed(c, "staff gate events", err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, e := range rows {
		var lastScan any // null = nobody has scanned at this event
		if e.LastScanAt.Unix() > 0 {
			lastScan = e.LastScanAt.UTC().Format(time.RFC3339)
		}
		items = append(items, gin.H{
			"id": e.Slug, "title": e.Title, "venue": e.Venue, "city": e.City, "status": e.Status,
			"startsAt": e.StartsAt.UTC().Format(time.RFC3339),
			"issued":   e.Issued, "checkedIn": e.CheckedIn, "refused": e.Refused, "lastScanAt": lastScan,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GET /staff/gate/scans
func (h staffOrderHandlers) gateScans(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, err := h.store.StaffRecentScans(ctx)
	if err != nil {
		h.failed(c, "staff recent scans", err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, s := range rows {
		items = append(items, gin.H{
			"result": s.Result, "at": s.CreatedAt.UTC().Format(time.RFC3339),
			"ticket": maskCode(s.Code), "by": s.ScannedBy, "orderRef": s.OrderRef,
			"event": gin.H{"id": s.EventSlug, "title": s.EventTitle},
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GET /staff/organizers
func (h staffOrderHandlers) organizers(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, err := h.store.StaffOrganizers(ctx)
	if err != nil {
		h.failed(c, "staff organizers", err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, o := range rows {
		items = append(items, gin.H{
			"ref": o.Ref, "fullName": o.FullName, "orgName": o.OrgName, "organizerType": o.OrganizerType,
			"city": o.City, "approvedAt": timeOrNil(o.ReviewedAt),
			"accountEmail": o.AccountEmail, // null = approved before accounts existed, never linked
			"events":       o.Events, "onSale": o.OnSale,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
