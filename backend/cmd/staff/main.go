// Command staff manages staff roles from the terminal.
//
//	go run ./cmd/staff grant you@example.com owner     give a role to an existing account
//	go run ./cmd/staff grant you@example.com customer  take staff access away
//	go run ./cmd/staff list                            show every staff member
//
// This is how the FIRST Owner is made. After that, Owners manage roles in the back office.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"

	"billevents/backend/internal/accounts"
	"billevents/backend/internal/config"
	"billevents/backend/internal/database"
)

const usage = `usage:
  go run ./cmd/staff grant <email> <role>
  go run ./cmd/staff list
roles: owner, admin, compliance, events, finance, support, auditor (or customer to remove access)`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "staff:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read .env: %w", err)
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	svc := accounts.New(db)

	switch {
	case args[0] == "list" && len(args) == 1:
		staff, err := svc.ListStaff(ctx)
		if err != nil {
			return err
		}
		if len(staff) == 0 {
			fmt.Println("No staff yet. Create an account on the website, then: go run ./cmd/staff grant <email> owner")
			return nil
		}
		for _, u := range staff {
			fmt.Printf("%-12s %-28s %s\n", u.Role, u.Email, u.Name)
		}
		return nil

	case args[0] == "grant" && len(args) == 3:
		email, role := strings.ToLower(strings.TrimSpace(args[1])), args[2]
		u, err := svc.SetRoleByEmail(ctx, "terminal", nil, email, role)
		switch {
		case errors.Is(err, accounts.ErrNoSuchUser):
			return fmt.Errorf("no account uses %s. Create it on the website first (Sign up), then run this again", email)
		case errors.Is(err, accounts.ErrUnknownRole):
			return fmt.Errorf("%q is not a role.\n%s", role, usage)
		case err != nil:
			return err
		}
		fmt.Printf("%s <%s> is now: %s\n", u.Name, u.Email, u.Role)
		return nil
	}
	return errors.New(usage)
}
