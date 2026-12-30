package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/fayda"
	"billevents/backend/internal/ratelimit"
)

// IdentityProvider is the Fayda sign-in. *fayda.Client fits.
type IdentityProvider interface {
	Begin(userID uuid.UUID) (string, error)
	Finish(ctx context.Context, userID uuid.UUID, state, code string) (fayda.Identity, error)
}

// IdentityStore keeps what Fayda said. *fayda.Store fits.
type IdentityStore interface {
	Save(ctx context.Context, userID uuid.UUID, id fayda.Identity) error
	Get(ctx context.Context, userID uuid.UUID) (fayda.Verified, error)
}

// IdentityDeps switches Fayda on. nil = off.
type IdentityDeps struct {
	Provider     IdentityProvider
	Store        IdentityStore
	CallbackPath string // the path of the address Fayda sends people back to
	ReturnURL    string // the organizer portal page to land on afterwards
}

type identityHandlers struct {
	IdentityDeps
	logger     *slog.Logger
	perAccount *ratelimit.Limiter
}

func newIdentityHandlers(d IdentityDeps, logger *slog.Logger) identityHandlers {
	return identityHandlers{IdentityDeps: d, logger: logger, perAccount: ratelimit.New(5, 5)}
}

// back sends the browser to the portal with the outcome in the address.
func (h identityHandlers) back(c *gin.Context, outcome string) {
	sep := "?"
	if strings.Contains(h.ReturnURL, "?") {
		sep = "&"
	}
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, h.ReturnURL+sep+"identity="+outcome)
}

// GET /organizer/identity/start : the browser NAVIGATES here (it is not a fetch).
func (h identityHandlers) start(c *gin.Context) {
	user, _ := currentUser(c)
	if !h.perAccount.Allow(user.ID.String()) {
		h.back(c, "too_many")
		return
	}
	address, err := h.Provider.Begin(user.ID)
	if err != nil {
		h.logger.Error("fayda begin", "error", err)
		h.back(c, "failed")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, address)
}

// GET <callback path>?code=...&state=... : Fayda sends the browser back here.
func (h identityHandlers) callback(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		h.back(c, "signed_out")
		return
	}
	if problem := c.Query("error"); problem != "" {
		if len(problem) > 60 {
			problem = problem[:60]
		}
		h.logger.Info("fayda returned an error", "error", problem)
		switch problem {
		case "consent_request_rejected", "consent_details_rejected", "invalid_accepted_claim":
			h.back(c, "cancelled")
		case "transaction_timeout", "invalid_transaction":
			h.back(c, "expired")
		default:
			h.back(c, "failed")
		}
		return
	}
	state, code := c.Query("state"), c.Query("code")
	if state == "" || code == "" || len(state) > 200 || len(code) > 4000 {
		h.back(c, "failed")
		return
	}

	// Several calls to Fayda and one to our database: a longer deadline than usual,
	// but shorter than the server's own 30-second write limit.
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()

	id, err := h.Provider.Finish(ctx, user.ID, state, code)
	if errors.Is(err, fayda.ErrUnknownAttempt) {
		h.back(c, "expired")
		return
	}
	if err != nil {
		h.logger.Error("fayda finish", "error", err)
		h.back(c, "failed")
		return
	}
	if err := h.Store.Save(ctx, user.ID, id); err != nil {
		h.logger.Error("fayda save", "error", err)
		h.back(c, "failed")
		return
	}
	// Field NAMES only. Never the values: they are personal data.
	h.logger.Info("fayda identity verified", "user", user.ID, "signed", id.Signed, "claims", id.ClaimNames)
	if !id.Signed {
		h.logger.Warn("fayda: signature not checked (its public key was not found). Production would refuse this.")
	}
	h.back(c, "verified")
}

// GET /organizer/identity : what the portal shows ("Verified as …").
func (h identityHandlers) status(c *gin.Context) {
	user, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	c.Header("Cache-Control", "no-store")
	v, err := h.Store.Get(ctx, user.ID)
	if errors.Is(err, fayda.ErrNotVerified) {
		c.JSON(http.StatusOK, gin.H{"verified": false})
		return
	}
	if err != nil {
		h.logger.Error("identity status", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"verified": true, "fullName": v.FullName, "dateOfBirth": dateOrNil(v.Birthdate),
		"phone": optional(contactPhone(v)), "verifiedAt": v.VerifiedAt.UTC().Format(time.RFC3339),
	})
}
