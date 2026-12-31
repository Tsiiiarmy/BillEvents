package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"billevents/backend/internal/accounts"
	"billevents/backend/internal/ratelimit"
)

// ResetService makes and uses password links. *accounts.Service fits.
type ResetService interface {
	StartReset(ctx context.Context, identifier string) (accounts.User, string, error)
	ResetPassword(ctx context.Context, token, password string) (accounts.User, error)
}

type resetHandlers struct {
	resets   ResetService
	messages *Messenger
	logger   *slog.Logger
	perID    *ratelimit.Limiter
}

func newResetHandlers(r ResetService, m *Messenger, logger *slog.Logger) resetHandlers {
	return resetHandlers{resets: r, messages: m, logger: logger, perID: ratelimit.New(1, 3)}
}

// POST /auth/forgot {id}. The answer is always the same, and always equally fast,
// so nobody can use it to find out who has an account.
func (h resetHandlers) forgot(c *gin.Context) {
	var req struct {
		ID string `json:"id"` // email or phone
	}
	if !decodeJSON(c, &req) {
		return
	}
	id := strings.TrimSpace(req.ID)
	byPhone := !strings.Contains(id, "@")
	valid := false
	if byPhone {
		id = normalizePhone(id)
		valid = phoneFormat.MatchString(id)
	} else {
		id = strings.ToLower(id)
		addr, err := mail.ParseAddress(id)
		valid = err == nil && addr.Address == id && len(id) <= 254
	}
	if !valid {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": gin.H{"id": "enter your email or your Ethiopian mobile number"}})
		return
	}
	if !h.perID.Allow(id) {
		tooMany(c)
		return
	}
	go h.send(id, byPhone) // in the background: how long it takes must not tell anything
	c.JSON(http.StatusAccepted, gin.H{"ok": true})
}

func (h resetHandlers) send(id string, byPhone bool) {
	defer func() {
		if r := recover(); r != nil { // outside a request, a panic would stop the server
			h.logger.Error("password reset panic", "error", r)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	u, token, err := h.resets.StartReset(ctx, id)
	switch {
	case errors.Is(err, accounts.ErrNoSuchUser):
		return
	case errors.Is(err, accounts.ErrTooManyResets):
		h.logger.Warn("password reset limit reached for an account")
		return
	case err != nil:
		h.logger.Error("start password reset", "error", err)
		return
	}
	h.messages.PasswordReset(ctx, u, token, byPhone)
	h.logger.Info("password reset requested", "user", u.ID)
}

// POST /auth/reset {token, password}
func (h resetHandlers) reset(c *gin.Context) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decodeJSON(c, &req) {
		return
	}
	fields := map[string]string{}
	checkPassword("password", req.Password, func(f, m string) { fields[f] = m })
	if len(fields) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": fields})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	u, err := h.resets.ResetPassword(ctx, req.Token, req.Password)
	if errors.Is(err, accounts.ErrBadReset) {
		c.JSON(http.StatusGone, gin.H{"error": "this link no longer works"})
		return
	}
	if err != nil {
		h.logger.Error("reset password", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	h.logger.Info("password reset", "user", u.ID)
	h.messages.PasswordChanged(c.Request.Context(), u)
	c.Status(http.StatusNoContent)
}
