package accounts

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"billevents/backend/internal/accounts/gen"
)

// StaffRoles are the roles that may enter the back office. "customer" is not one of them.
var StaffRoles = map[string]bool{
	"owner": true, "admin": true, "compliance": true, "events": true,
	"finance": true, "support": true, "auditor": true,
}

// IsStaff reports whether a role belongs to a staff member.
func IsStaff(role string) bool { return StaffRoles[role] }

var (
	ErrUnknownRole = errors.New("unknown role")
	ErrNoSuchUser  = errors.New("no account with that email")
	ErrLastOwner   = errors.New("the last owner cannot lose the owner role")
	ErrOwnRole     = errors.New("nobody may change their own role")
)

// SetRole gives an account a role ("customer" takes staff access away).
// by describes who is doing it, for the audit trail. actor is that person's id,
// or nil when the change comes from the terminal.
func (s *Service) SetRole(ctx context.Context, by string, actor *uuid.UUID, target uuid.UUID, role string) (User, error) {
	if role != "customer" && !IsStaff(role) {
		return User{}, ErrUnknownRole
	}
	if actor != nil && *actor == target {
		return User{}, ErrOwnRole
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return User{}, fmt.Errorf("set role: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	// Lock the Owners first, always in the same order (no deadlocks), then the target.
	owners, err := q.ListOwnersForUpdate(ctx)
	if err != nil {
		return User{}, fmt.Errorf("set role: lock owners: %w", err)
	}
	u, err := q.GetUserForUpdate(ctx, target)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSuchUser
	}
	if err != nil {
		return User{}, fmt.Errorf("set role: lock user: %w", err)
	}
	if u.Role == role {
		return toUser(u), nil // nothing to change, nothing to record
	}
	if u.Role == "owner" && len(owners) <= 1 {
		return User{}, ErrLastOwner
	}

	updated, err := q.SetUserRole(ctx, gen.SetUserRoleParams{ID: target, Role: role})
	if err != nil {
		return User{}, fmt.Errorf("set role: %w", err)
	}
	if err := q.InsertRoleChange(ctx, gen.InsertRoleChangeParams{
		UserID: target, FromRole: u.Role, ToRole: role, ChangedBy: by,
	}); err != nil {
		return User{}, fmt.Errorf("set role: audit: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, fmt.Errorf("set role: commit: %w", err)
	}
	return toUser(updated), nil
}

// SetRoleByEmail finds the account by email, then calls SetRole.
func (s *Service) SetRoleByEmail(ctx context.Context, by string, actor *uuid.UUID, email, role string) (User, error) {
	u, err := s.q.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSuchUser
	}
	if err != nil {
		return User{}, fmt.Errorf("set role: find user: %w", err)
	}
	return s.SetRole(ctx, by, actor, u.ID, role)
}

// SignOutEverywhere ends every session of one account, on every device, at once.
func (s *Service) SignOutEverywhere(ctx context.Context, id uuid.UUID) error {
	if err := s.q.DeleteUserSessions(ctx, id); err != nil {
		return fmt.Errorf("sign out everywhere: %w", err)
	}
	return nil
}

// ListStaff returns every account that has a staff role.
func (s *Service) ListStaff(ctx context.Context) ([]gen.ListStaffRow, error) {
	rows, err := s.q.ListStaff(ctx)
	if err != nil {
		return nil, fmt.Errorf("list staff: %w", err)
	}
	return rows, nil
}

// ListRoleChanges returns the latest role changes, newest first.
func (s *Service) ListRoleChanges(ctx context.Context) ([]gen.ListRoleChangesRow, error) {
	rows, err := s.q.ListRoleChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("list role changes: %w", err)
	}
	return rows, nil
}
