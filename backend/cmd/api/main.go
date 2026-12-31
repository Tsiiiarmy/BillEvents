package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"billevents/backend/internal/accounts"
	"billevents/backend/internal/applications"
	"billevents/backend/internal/config"
	"billevents/backend/internal/database"
	"billevents/backend/internal/events"
	"billevents/backend/internal/httpapi"
	"billevents/backend/internal/orders"
	"billevents/backend/internal/storage"
)

// How long we wait for in-flight requests when shutting down.
const shutdownTimeout = 10 * time.Second

func main() {
	// All the real work is in run(). main only decides the exit code.
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

func run() error {
	// Development convenience: read .env if it exists.
	// Variables already set in the environment always win over the file.
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read .env: %w", err)
	}

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	logger := newLogger(cfg)
	slog.SetDefault(logger)

	// Connect to PostgreSQL. If it's unreachable, refuse to start (fail fast).
	db, err := database.Connect(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close() // runs last, after the server has finished its requests
	logger.Info("database connected")

	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode) // no debug noise in production
	}

	// ONE store per area, shared by the public, organizer and staff routes.
	accountService := accounts.New(db)
	appStore := applications.NewStore(db)
	eventStore := events.NewStore(db)
	orderStore := orders.NewStore(db)

	// The secret that signs ticket QR codes. Whoever has it can forge tickets.
	signingKey := os.Getenv("TICKET_SIGNING_KEY")
	if signingKey == "" {
		if cfg.IsProduction() {
			return errors.New("TICKET_SIGNING_KEY is required in production")
		}
		signingKey = "dev-only-ticket-signing-key-never-use-in-production"
		logger.Warn("TICKET_SIGNING_KEY not set: using the built-in development key")
	}
	ticketSigner, err := orders.NewSigner(signingKey)
	if err != nil {
		return err
	}

	// Two separate folders: public event photos, and private KYC documents.
	media, err := storage.NewLocal(cfg.UploadDir)
	if err != nil {
		return err
	}
	private, err := storage.NewLocal(cfg.PrivateDir)
	if err != nil {
		return err
	}

	// Every upload passes the virus scanner before it is saved.
	scanner, err := setupScanner(cfg, logger)
	if err != nil {
		return err
	}

	// FAYDA 1 of 3: the national ID check. Off when its settings are missing.
	// The code is in cmd/api/fayda.go.
	identity, callbackPort, err := setupFayda(cfg, db, logger)
	if err != nil {
		return err
	}

	// Email and SMS: a saved queue, and the texts that go into it.
	queue, messages, err := setupMessages(cfg, db, logger)
	if err != nil {
		return err
	}

	router, err := httpapi.NewRouter(logger, httpapi.Deps{
		DB:               db,
		Accounts:         accountService,
		StaffUsers:       accountService,
		StaffAdmin:       accountService,
		OrganizerApps:    appStore,
		Documents:        appStore,
		Staff:            appStore,
		Events:           eventStore,
		StaffEvents:      eventStore,
		EventAudit:       eventStore,
		OrganizerEvents:  eventStore,
		Orders:           orderStore,
		Gate:             orderStore,
		StaffOrders:      orderStore,
		Tickets:          ticketSigner,
		Identity:         identity, // FAYDA 2 of 3
		Resets:           accountService,
		Messages:         messages,
		Media:            httpapi.ScanUploads(media, scanner, logger),
		Private:          httpapi.ScanUploads(private, scanner, logger),
		CORSOrigins:      cfg.CORSOrigins,
		SecureCookies:    cfg.IsProduction(),
		AllowMockPayment: !cfg.IsProduction(), // BillPay
	})
	if err != nil {
		return fmt.Errorf("build router: %w", err)
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second, // uploads on mobile data need more than 10 seconds
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// FAYDA 3 of 3: in development, also listen on the port the sandbox sends
	// people back to. The function it returns closes that listener at the end.
	closeCallback := listenForFayda(callbackPort, router, logger)
	defer closeCallback()

	// ctx is "cancelled" when Ctrl+C (Interrupt) or SIGTERM arrives.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Background job: every minute, end unpaid orders whose hold ran out and put
	// their tickets back on sale. It stops by itself when the server is told to stop.
	go sweepExpiredOrders(ctx, orderStore, logger)

	// Background job: send waiting emails and SMS.
	go queue.Run(ctx)

	// Run the server in a goroutine so this function can wait for a stop signal.
	serverErr := make(chan error, 1)
	go func() {
		logger.Info("server starting", "addr", cfg.Addr, "env", cfg.Env)
		serverErr <- srv.ListenAndServe()
	}()

	// Wait for whichever happens first.
	select {
	case err := <-serverErr:
		return fmt.Errorf("server stopped unexpectedly: %w", err)
	case <-ctx.Done():
		logger.Info("shutdown signal received, finishing in-flight requests")
	}

	// Stop accepting new requests, finish current ones, give up after shutdownTimeout.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown failed: %w", err)
	}

	logger.Info("server stopped cleanly")
	return nil
}

func sweepExpiredOrders(ctx context.Context, store *orders.Store, logger *slog.Logger) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			// Its own short deadline: one slow sweep must never pile up behind the next.
			sweep, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			n, err := store.ExpireOverdue(sweep)
			cancel()
			if err != nil {
				logger.Error("expire unpaid orders", "error", err)
			} else if n > 0 {
				logger.Info("unpaid orders expired, tickets back on sale", "orders", n)
			}
		}
	}
}

// newLogger: readable text on your laptop, JSON in production.
func newLogger(cfg config.Config) *slog.Logger {
	if cfg.IsProduction() {
		return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
}
