package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/accounts"
	accgen "billevents/backend/internal/accounts/gen"
)

// StaffAdminStore is what the Owner needs to manage the team. *accounts.Service fits.
type StaffAdminStore interface {
	ListStaff(ctx context.Context) ([]accgen.ListStaffRow, error)
	ListRoleChanges(ctx context.Context) ([]accgen.ListRoleChangesRow, error)
	SetRoleByEmail(ctx context.Context, by string, actor *uuid.UUID, email, role string) (accounts.User, error)
	SignOutEverywhere(ctx context.Context, id uuid.UUID) error
}

type staffAdminHandlers struct {
	store  StaffAdminStore
	logger *slog.Logger
}

func (h staffAdminHandlers) fail(c *gin.Context, what string, err error) {
	h.logger.Error(what, "error", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
}

// GET /staff/team
func (h staffAdminHandlers) list(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, err := h.store.ListStaff(ctx)
	if err != nil {
		h.fail(c, "list staff", err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, u := range rows {
		items = append(items, gin.H{
			"id": u.ID, "name": u.Name, "email": u.Email, "phone": u.Phone, "role": u.Role,
			"joinedAt": u.CreatedAt.UTC().Format(time.RFC3339), "lastSignInAt": timeOrNil(u.LastSignInAt),
			"liveSessions": u.LiveSessions,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type roleRequest struct {
	Email string `json:"email"`
	Role  string `json:"role"` // a staff role, or "customer" to remove staff access
}

// POST /staff/team
func (h staffAdminHandlers) setRole(c *gin.Context) {
	var req roleRequest
	if !decodeJSON(c, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	fields := gin.H{}
	if email == "" || len(email) > 254 || !strings.Contains(email, "@") {
		fields["email"] = "enter the email of an existing account"
	}
	if req.Role != "customer" && !accounts.IsStaff(req.Role) {
		fields["role"] = "choose a valid role"
	}
	if len(fields) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": fields})
		return
	}

	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	u, err := h.store.SetRoleByEmail(ctx, fmt.Sprintf("%s <%s>", me.Name, me.Email), &me.ID, email, req.Role)
	switch {
	case errors.Is(err, accounts.ErrNoSuchUser):
		c.JSON(http.StatusNotFound, gin.H{"error": "no account uses that email. The person must create an account first.", "fields": gin.H{"email": "no account with this email"}})
		return
	case errors.Is(err, accounts.ErrOwnRole):
		c.JSON(http.StatusConflict, gin.H{"error": "you can't change your own role. Ask another owner."})
		return
	case errors.Is(err, accounts.ErrLastOwner):
		c.JSON(http.StatusConflict, gin.H{"error": "this is the last owner. Make someone else an owner first."})
		return
	case err != nil:
		h.fail(c, "set role", err)
		return
	}
	h.logger.Info("staff role changed", "target", u.ID, "role", u.Role, "by", me.ID)
	c.JSON(http.StatusOK, userView(u))
}

// POST /staff/team/:id/signout
func (h staffAdminHandlers) signOut(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	if err := h.store.SignOutEverywhere(ctx, id); err != nil {
		h.fail(c, "sign out everywhere", err)
		return
	}
	me, _ := currentUser(c)
	h.logger.Info("staff signed out everywhere", "target", id, "by", me.ID)
	c.Status(http.StatusNoContent)
}

// GET /staff/role-changes
func (h staffAdminHandlers) changes(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	rows, err := h.store.ListRoleChanges(ctx)
	if err != nil {
		h.fail(c, "list role changes", err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		items = append(items, gin.H{
			"id": r.ID, "name": r.UserName, "email": r.UserEmail, "fromRole": r.FromRole, "toRole": r.ToRole,
			"changedBy": r.ChangedBy, "at": r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
