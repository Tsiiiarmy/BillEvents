package main

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"billevents/backend/internal/config"
	"billevents/backend/internal/fayda"
	"billevents/backend/internal/httpapi"
)

// setupFayda reads the FAYDA_ settings. Without them the feature stays off (nil).
// The string is an extra port to listen on in development, or "".
func setupFayda(cfg config.Config, db *pgxpool.Pool, logger *slog.Logger) (*httpapi.IdentityDeps, string, error) {
	id, key := os.Getenv("FAYDA_CLIENT_ID"), os.Getenv("FAYDA_PRIVATE_KEY")
	if id == "" || key == "" {
		logger.Warn("FAYDA_CLIENT_ID or FAYDA_PRIVATE_KEY not set: Fayda is off")
		return nil, "", nil
	}
	env := func(name, fallback string) string {
		if v := os.Getenv(name); v != "" {
			return v
		}
		return fallback
	}

	// The defaults are Fayda's sandbox, test client 6.
	fc := fayda.Config{
		ClientID: id, PrivateKeyB64: key,
		RedirectURI:   env("FAYDA_REDIRECT_URI", "http://localhost:3001/callback"),
		AuthorizeURL:  env("FAYDA_AUTHORIZE_URL", "https://esignet.ida.fayda.et/authorize"),
		TokenURL:      env("FAYDA_TOKEN_URL", "https://esignet.ida.fayda.et/v1/esignet/oauth/v2/token"),
		UserinfoURL:   env("FAYDA_USERINFO_URL", "https://esignet.ida.fayda.et/v1/esignet/oidc/userinfo"),
		JWKSURL:       os.Getenv("FAYDA_JWKS_URL"),
		RequireSigned: cfg.IsProduction(),
	}
	client, err := fayda.New(fc)
	if err != nil {
		return nil, "", err
	}
	back, err := url.Parse(fc.RedirectURI)
	if err != nil || back.Path == "" || back.Path == "/" {
		return nil, "", errors.New("FAYDA_REDIRECT_URI must be a full address with a path")
	}

	port := ""
	if !cfg.IsProduction() && back.Port() != "" && !strings.HasSuffix(cfg.Addr, ":"+back.Port()) {
		port = back.Port()
	}
	logger.Info("fayda identity check enabled", "callback", fc.RedirectURI)
	return &httpapi.IdentityDeps{
		Provider: client, Store: fayda.NewStore(db), CallbackPath: back.Path,
		ReturnURL: env("FAYDA_RETURN_URL", "http://localhost:5174/organizer/register"),
	}, port, nil
}

// listenForFayda opens a second door in development: the sandbox sends people back
// to port 3001, not 8080. It returns the function that closes it.
func listenForFayda(port string, handler http.Handler, logger *slog.Logger) func() {
	if port == "" {
		return func() {}
	}
	srv := &http.Server{
		Addr: "localhost:" + port, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second,
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("fayda callback listener", "error", err)
		}
	}()
	logger.Info("also listening for the Fayda callback", "addr", srv.Addr)
	return func() { _ = srv.Close() }
}
