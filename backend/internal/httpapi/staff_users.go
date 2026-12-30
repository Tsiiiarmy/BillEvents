package httpapi

import (
	"context"
	"encoding/base64"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/accounts"
	accgen "billevents/backend/internal/accounts/gen"
)

// StaffUserStore is what the back office needs to look at accounts. *accounts.Service fits.
type StaffUserStore interface {
	ListUsers(ctx context.Context, search string, before *accounts.UserCursor, limit int) ([]accgen.ListUsersRow, *accounts.UserCursor, error)
	UserStats(ctx context.Context) (accgen.CountUserStatsRow, error)
	ListSignIns(ctx context.Context, beforeID int64, limit int) ([]accgen.ListSignInsRow, int64, error)
}

type staffUserHandlers struct {
	store  StaffUserStore
	logger *slog.Logger
}

func (h staffUserHandlers) fail(c *gin.Context, what string, err error) {
	h.logger.Error(what, "error", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
}

func packUserCursor(c *accounts.UserCursor) string {
	if c == nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(c.Before.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()))
}

func unpackUserCursor(s string) (*accounts.UserCursor, bool) {
	if s == "" {
		return nil, true // first page
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	timePart, idPart, found := strings.Cut(string(b), "|")
	if !found {
		return nil, false
	}
	t, err1 := time.Parse(time.RFC3339Nano, timePart)
	id, err2 := uuid.Parse(idPart)
	if err1 != nil || err2 != nil {
		return nil, false
	}
	return &accounts.UserCursor{Before: t, ID: id}, true
}

// GET /staff/users?q=&limit=&cursor=
func (h staffUserHandlers) list(c *gin.Context) {
	search := strings.TrimSpace(c.Query("q"))
	if utf8.RuneCountInString(search) > 80 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": gin.H{"q": "must be at most 80 characters"}})
		return
	}
	before, ok := unpackUserCursor(c.Query("cursor"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cursor"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, next, err := h.store.ListUsers(ctx, search, before, limit)
	if err != nil {
		h.fail(c, "list users", err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, u := range rows {
		// Never the password hash: it isn't even selected by the query.
		items = append(items, gin.H{
			"id": u.ID, "name": u.Name, "email": u.Email, "phone": u.Phone, "role": u.Role,
			"joinedAt":     u.CreatedAt.UTC().Format(time.RFC3339),
			"lastSignInAt": timeOrNil(u.LastSignInAt),
			"liveSessions": u.LiveSessions,
		})
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"items": items, "nextCursor": packUserCursor(next)})
}

// GET /staff/user-stats
func (h staffUserHandlers) stats(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	s, err := h.store.UserStats(ctx)
	if err != nil {
		h.fail(c, "user stats", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"totalUsers": s.TotalUsers, "newThisWeek": s.NewThisWeek,
		"signedInToday": s.SignedInToday, "withLiveSession": s.WithLiveSession,
	})
}

// GET /staff/sign-ins?before=&limit=
func (h staffUserHandlers) signIns(c *gin.Context) {
	before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
	if err != nil || before < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid cursor"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))

	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, next, err := h.store.ListSignIns(ctx, before, limit)
	if err != nil {
		h.fail(c, "list sign-ins", err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		items = append(items, gin.H{
			"id": r.ID, "at": r.CreatedAt.UTC().Format(time.RFC3339),
			"userId": r.UserID, "name": r.Name, "email": r.Email, "role": r.Role,
		})
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"items": items, "nextBefore": next})
}
