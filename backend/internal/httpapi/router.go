// Package httpapi holds everything about our HTTP API:
// routes, middleware and handlers.
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

// NewRouter builds the router with all routes and middleware.
func NewRouter(logger *slog.Logger, deps Deps) (*gin.Engine, error) {
	r := gin.New() // an empty router: we choose our own middleware

	// Order matters. The logger is outermost, so it also logs
	// requests whose handler crashed.
	r.Use(requestLogger(logger))
	r.Use(gin.CustomRecovery(func(c *gin.Context, err any) {
		logger.Error("panic recovered", "error", err, "path", c.Request.URL.Path)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}))

	// We are not behind a proxy yet, so trust none.
	if err := r.SetTrustedProxies(nil); err != nil {
		return nil, err
	}

	// Every error from our API is JSON, never plain text.
	r.HandleMethodNotAllowed = true
	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	})
	r.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"error": "method not allowed"})
	})

	// CORS must be added BEFORE the routes, so every route gets it.
	if len(deps.CORSOrigins) > 0 {
		r.Use(corsMiddleware(deps.CORSOrigins))
	}

	// ───────────── Public ─────────────
	r.GET("/health", handleHealth(deps.DB, logger))

	if deps.Applications != nil {
		apps := applicationHandlers{store: deps.Applications, logger: logger, allowDevIdentity: deps.AllowDevIdentity}
		r.POST("/applications", apps.create)
		r.GET("/applications/:ref", apps.get)
	}

	if deps.Media != nil {
		r.GET("/media/:key", handleMedia(deps.Media))
	}

	if deps.Events != nil {
		eh := eventHandlers{store: deps.Events, logger: logger}
		r.GET("/events", eh.list)
		r.GET("/events/:slug", eh.get)
	}

	// KYC documents: applicants upload with their token. Reading them is a staff route, below.
	var docs *documentHandlers
	if deps.Documents != nil && deps.Private != nil {
		docs = &documentHandlers{store: deps.Documents, private: deps.Private, logger: logger}
		r.POST("/applications/:ref/documents", docs.upload)
	}

	// ───────────── Accounts: sign up, sign in, sessions ─────────────
	var ah authHandlers
	if deps.Accounts != nil {
		ah = newAuthHandlers(deps.Accounts, logger, deps.SecureCookies)
		auth := r.Group("/auth", checkOrigin(deps.CORSOrigins), ah.loadUser())
		auth.POST("/signup", ah.limitIP(), ah.signUp)
		auth.POST("/signin", ah.limitIP(), ah.signIn)
		auth.POST("/signout", ah.signOut)
		auth.GET("/me", requireUser(), ah.me)
		auth.PUT("/me", requireUser(), ah.updateMe)
		auth.POST("/password", requireUser(), ah.limitIP(), ah.changePassword)
	}

	// ───────────── Organizer portal: needs an APPROVED organizer ─────────────
	if deps.OrganizerEvents != nil && deps.Applications != nil {
		oh := organizerEventHandlers{store: deps.OrganizerEvents, media: deps.Media, logger: logger}
		org := r.Group("/organizer", requireOrganizer(deps.Applications, deps.AllowDevIdentity, logger))
		org.GET("/events", oh.list)
		org.POST("/events", oh.create)
		org.GET("/events/:slug", oh.get)
		org.PUT("/events/:slug", oh.update)
		org.POST("/events/:slug/:action", oh.act)
		org.POST("/events/:slug/images", oh.addImage)
		org.DELETE("/events/:slug/images/:id", oh.removeImage)
	}

	// ───────────── Back office ─────────────
	// Every /staff route needs a signed-in STAFF account (no accounts = no back office).
	// Then each route names the roles that may use it. The Owner may use all of them.
	if deps.Accounts != nil {
		staff := r.Group("/staff", checkOrigin(deps.CORSOrigins), ah.loadUser(), requireStaff())

		readApplications := allow("admin", "compliance", "auditor")
		decideApplications := allow("admin", "compliance")
		readAudit := allow("admin", "compliance", "auditor")
		readEvents := allow("admin", "events", "auditor")
		actOnEvents := allow("admin", "events")
		readAccounts := allow("admin", "support", "auditor")
		ownerOnly := allow() // nobody but the Owner

		if deps.Staff != nil {
			sh := staffHandlers{store: deps.Staff, logger: logger}
			staff.GET("/stats", sh.stats) // dashboard counts: any staff member
			staff.GET("/applications", readApplications, sh.list)
			staff.GET("/applications/:ref", readApplications, sh.get)
			staff.POST("/applications/:ref/decision", decideApplications, sh.decide)
			staff.GET("/audit", readAudit, sh.audit)
		}
		if docs != nil {
			staff.GET("/applications/:ref/documents", readApplications, docs.list)
			staff.GET("/applications/:ref/documents/:id", readApplications, docs.open)
		}
		if deps.StaffEvents != nil {
			eh := staffEventHandlers{store: deps.StaffEvents, logger: logger}
			staff.GET("/events", readEvents, eh.list)
			staff.GET("/event-stats", readEvents, eh.stats)
			staff.GET("/events/:slug", readEvents, eh.get)
			staff.POST("/events/:slug/action", actOnEvents, eh.act)
		}
		if deps.StaffUsers != nil {
			uh := staffUserHandlers{store: deps.StaffUsers, logger: logger}
			staff.GET("/users", readAccounts, uh.list)
			staff.GET("/user-stats", readAccounts, uh.stats)
			staff.GET("/sign-ins", readAccounts, uh.signIns)
		}
		if deps.StaffAdmin != nil {
			th := staffAdminHandlers{store: deps.StaffAdmin, logger: logger}
			staff.GET("/team", ownerOnly, th.list)
			staff.POST("/team", ownerOnly, th.setRole)
			staff.POST("/team/:id/signout", ownerOnly, th.signOut)
			staff.GET("/role-changes", ownerOnly, th.changes)
		}
	}

	return r, nil
}