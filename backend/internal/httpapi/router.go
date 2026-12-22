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

	// Accounts: sign up, sign in, sessions.
	if deps.Accounts != nil {
		ah := newAuthHandlers(deps.Accounts, logger, deps.SecureCookies)
		auth := r.Group("/auth", checkOrigin(deps.CORSOrigins), ah.loadUser())
		auth.POST("/signup", ah.limitIP(), ah.signUp)
		auth.POST("/signin", ah.limitIP(), ah.signIn)
		auth.POST("/signout", ah.signOut)
		auth.GET("/me", requireUser(), ah.me)
		auth.PUT("/me", requireUser(), ah.updateMe)
		auth.POST("/password", requireUser(), ah.limitIP(), ah.changePassword)
	}	

		// Back office: who has an account, and who signed in when.
	if deps.StaffUsers != nil && deps.StaffKey != "" {
		uh := staffUserHandlers{store: deps.StaffUsers, logger: logger}
		people := r.Group("/staff", requireStaffKey(deps.StaffKey))
		people.GET("/users", uh.list)
		people.GET("/user-stats", uh.stats)
		people.GET("/sign-ins", uh.signIns)
	}

		// KYC documents: applicants upload with their token; only staff may read.
	if deps.Documents != nil && deps.Private != nil {
		dh := documentHandlers{store: deps.Documents, private: deps.Private, logger: logger}
		r.POST("/applications/:ref/documents", dh.upload)
		if deps.StaffKey != "" {
			docs := r.Group("/staff", requireStaffKey(deps.StaffKey))
			docs.GET("/applications/:ref/documents", dh.list)
			docs.GET("/applications/:ref/documents/:id", dh.open)
		}
	}
	
	// Organizer portal. Every /organizer route needs an APPROVED organizer.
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


	// Back office. Every /staff route needs the staff key (checked BEFORE the handler runs).
	if deps.Staff != nil && deps.StaffKey != "" {
		sh := staffHandlers{store: deps.Staff, logger: logger}
		staff := r.Group("/staff", requireStaffKey(deps.StaffKey))
		staff.GET("/applications", sh.list)
		staff.GET("/applications/:ref", sh.get)
		staff.POST("/applications/:ref/decision", sh.decide)
		staff.GET("/stats", sh.stats)
		staff.GET("/audit", sh.audit)

		if deps.StaffEvents != nil {
			eh := staffEventHandlers{store: deps.StaffEvents, logger: logger}
			staff.GET("/events", eh.list)
			staff.GET("/event-stats", eh.stats)
			staff.GET("/events/:slug", eh.get)
			staff.POST("/events/:slug/action", eh.act)
		}
	}

	return r, nil
}