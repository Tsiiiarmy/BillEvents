package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"billevents/backend/internal/config"
	"billevents/backend/internal/httpapi"
	"billevents/backend/internal/notify"
)

// setupMessages connects email and SMS. Without settings both results are nil: off.
func setupMessages(cfg config.Config, db *pgxpool.Pool, logger *slog.Logger) (*notify.Queue, *httpapi.Messenger, error) {
	email, sms, err := notify.Load(os.Getenv)
	if err != nil {
		return nil, nil, err
	}
	if email == nil && sms == nil {
		if cfg.IsProduction() {
			return nil, nil, errors.New("email or SMS settings are required in production")
		}
		logger.Warn("no email or SMS settings: messages and password reset are off")
		return nil, nil, nil
	}
	site, portal := strings.TrimRight(os.Getenv("PUBLIC_SITE_URL"), "/"), strings.TrimRight(os.Getenv("ORGANIZER_SITE_URL"), "/")
	if cfg.IsProduction() && (site == "" || portal == "") {
		return nil, nil, errors.New("PUBLIC_SITE_URL and ORGANIZER_SITE_URL are required in production")
	}
	if site == "" {
		site = "http://localhost:5173"
	}
	if portal == "" {
		portal = "http://localhost:5174"
	}

	ownerOf := func(ctx context.Context, slug string) (httpapi.Contact, error) {
		var c httpapi.Contact
		err := db.QueryRow(ctx, `
			SELECT a.email, a.phone
			FROM events e
			JOIN event_owners o ON o.event_id = e.id
			JOIN organizer_applications a ON a.id = o.application_id
			WHERE e.slug = $1`, slug).Scan(&c.Email, &c.Phone)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Contact{}, nil // a sample event: nobody to tell
		}
		return c, err
	}

	queue := notify.NewQueue(db, email, sms, logger)
	logger.Info("messages enabled", "email", email != nil, "sms", sms != nil)
	return queue, &httpapi.Messenger{Queue: queue, OwnerOf: ownerOf, SiteURL: site, PortalURL: portal, Logger: logger}, nil
}
