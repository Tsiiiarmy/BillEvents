package accounts

import (
	"context"
	"errors"
	"testing"
)

func TestRolesCanBeGrantedButTheSystemProtectsItself(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	tsion, _ := s.SignUp(ctx, "Tsion Getachew", "tsion@example.com", "+251911111111", pw)
	hana, _ := s.SignUp(ctx, "Hana Bekele", "hana@example.com", "+251922222222", pw)

	// The first Owner comes from the terminal (no actor).
	owner, err := s.SetRoleByEmail(ctx, "terminal", nil, "tsion@example.com", "owner")
	if err != nil || owner.Role != "owner" {
		t.Fatalf("grant owner: role=%q err=%v", owner.Role, err)
	}

	// The Owner gives Hana a role.
	if u, err := s.SetRole(ctx, "Tsion <tsion@example.com>", &tsion.ID, hana.ID, "compliance"); err != nil || u.Role != "compliance" {
		t.Fatalf("grant compliance: role=%q err=%v", u.Role, err)
	}

	// Refusals.
	if _, err := s.SetRole(ctx, "Tsion", &tsion.ID, tsion.ID, "admin"); !errors.Is(err, ErrOwnRole) {
		t.Errorf("changing your own role: err = %v, want ErrOwnRole", err)
	}
	if _, err := s.SetRole(ctx, "terminal", nil, tsion.ID, "customer"); !errors.Is(err, ErrLastOwner) {
		t.Errorf("removing the last owner: err = %v, want ErrLastOwner", err)
	}
	if _, err := s.SetRole(ctx, "terminal", nil, hana.ID, "king"); !errors.Is(err, ErrUnknownRole) {
		t.Errorf("an invented role: err = %v, want ErrUnknownRole", err)
	}
	if _, err := s.SetRoleByEmail(ctx, "terminal", nil, "nobody@example.com", "admin"); !errors.Is(err, ErrNoSuchUser) {
		t.Errorf("an unknown email: err = %v, want ErrNoSuchUser", err)
	}

	// With a second Owner, the first may step down.
	if _, err := s.SetRole(ctx, "Tsion", &tsion.ID, hana.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if u, err := s.SetRole(ctx, "Hana", &hana.ID, tsion.ID, "customer"); err != nil || u.Role != "customer" {
		t.Errorf("stepping down with another owner present: role=%q err=%v", u.Role, err)
	}

	staff, _ := s.ListStaff(ctx)
	if len(staff) != 1 || staff[0].ID != hana.ID {
		t.Errorf("staff = %d people, want only Hana", len(staff))
	}

	// Every real change left a line; the refused ones left none.
	changes, _ := s.ListRoleChanges(ctx)
	if len(changes) != 4 {
		t.Errorf("role changes recorded = %d, want 4", len(changes))
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM staff_role_changes`); err == nil {
		t.Error("the role history must be append-only")
	}
}

func TestSignOutEverywhere(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	u, _ := s.SignUp(ctx, "Abebe", "abebe@example.com", "+251911234567", pw)
	laptop, _, _ := s.StartSession(ctx, u.ID, 3600e9)
	phone, _, _ := s.StartSession(ctx, u.ID, 3600e9)

	if err := s.SignOutEverywhere(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	for _, ticket := range []string{laptop, phone} {
		if _, err := s.UserForSession(ctx, ticket); !errors.Is(err, ErrNoSession) {
			t.Errorf("a ticket survived: err = %v", err)
		}
	}
}
