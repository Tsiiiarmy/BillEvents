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

	// ───────────── Public: no account needed ─────────────
	r.GET("/health", handleHealth(deps.DB, logger))

	if deps.Media != nil {
		r.GET("/media/:key", handleMedia(deps.Media))
	}
	if deps.Events != nil {
		eh := eventHandlers{store: deps.Events, logger: logger}
		r.GET("/events", eh.list)
		r.GET("/events/:slug", eh.get)
	}

	// Everything below needs to know who is asking. No accounts = none of it exists.
	if deps.Accounts == nil {
		return r, nil
	}
	ah := newAuthHandlers(deps.Accounts, logger, deps.SecureCookies)
	ah.messages = deps.Messages
	signedIn := []gin.HandlerFunc{checkOrigin(deps.CORSOrigins), ah.loadUser()}
	account := append(signedIn[:len(signedIn):len(signedIn)], requireUser()) // signed in AND must be

	// ───────────── Accounts: sign up, sign in, sessions ─────────────
	auth := r.Group("/auth", signedIn...)
	auth.POST("/signup", ah.limitIP(), ah.signUp)
	auth.POST("/signin", ah.limitIP(), ah.signIn)
	auth.POST("/signout", ah.signOut)
	auth.GET("/me", requireUser(), ah.me)
	auth.PUT("/me", requireUser(), ah.updateMe)
	auth.POST("/password", requireUser(), ah.limitIP(), ah.changePassword)
	if deps.Resets != nil && deps.Messages != nil {
		rh := newResetHandlers(deps.Resets, deps.Messages, logger)
		auth.POST("/forgot", ah.limitIP(), rh.forgot)
		auth.POST("/reset", ah.limitIP(), rh.reset)
	}

	// ───────────── Buying tickets: any signed-in account ─────────────
	if deps.Orders != nil {
		oh := newOrderHandlers(deps.Orders, logger, deps.AllowMockPayment, deps.Tickets)
		oh.messages = deps.Messages
		ord := r.Group("/orders", account...)
		ord.GET("", oh.list)
		ord.POST("", oh.create)
		ord.GET("/:ref", oh.get)
		ord.POST("/:ref/pay", oh.pay)
		ord.POST("/:ref/cancel", oh.cancel)
	}

	// ───────────── The door: the account that owns the event ─────────────
	if deps.Gate != nil && deps.Tickets != nil {
		gh := newGateHandlers(deps.Gate, deps.Tickets, logger)
		gate := r.Group("/gate", account...)
		gate.GET("/:slug", gh.get)
		gate.POST("/:slug/scan", gh.scan)
		gate.POST("/:slug/undo", gh.undo)
	}

	// ───────────── Organizer portal: a signed-in account ─────────────
	if deps.OrganizerApps != nil {
		org := r.Group("/organizer", account...)

		// Applying: any signed-in account.
		oa := organizerAppHandlers{store: deps.OrganizerApps, private: deps.Private, logger: logger}
		if deps.Identity != nil {
			oa.identity = deps.Identity.Store
		}
		org.GET("/application", oa.mine)
		org.POST("/application", oa.submit)
		org.PUT("/application", oa.resubmit)
		org.POST("/application/documents", oa.upload)

		// Proving who you are, on Fayda's own page.
		if deps.Identity != nil {
			ih := newIdentityHandlers(*deps.Identity, logger)
			org.GET("/identity", ih.status)
			org.GET("/identity/start", ih.start)
			// Outside the group: someone whose session ended gets a friendly page, not JSON.
			r.GET(deps.Identity.CallbackPath, ah.loadUser(), ih.callback)
		}

		// Events: only an account whose application was APPROVED.
		if deps.OrganizerEvents != nil {
			oh := organizerEventHandlers{store: deps.OrganizerEvents, media: deps.Media, logger: logger}
			ev := org.Group("/events", requireApprovedOrganizer(deps.OrganizerApps, logger))
			ev.GET("", oh.list)
			ev.POST("", oh.create)
			ev.GET("/:slug", oh.get)
			ev.PUT("/:slug", oh.update)
			ev.POST("/:slug/:action", oh.act)
			ev.POST("/:slug/images", oh.addImage)
			ev.DELETE("/:slug/images/:id", oh.removeImage)
		}
	}

	// ───────────── Back office: a signed-in STAFF account ─────────────
	// Each route names the roles that may use it. The Owner may use all of them.
	staff := r.Group("/staff", append(signedIn[:len(signedIn):len(signedIn)], requireStaff())...)

	readApplications := allow("admin", "compliance", "auditor")
	decideApplications := allow("admin", "compliance")
	readAudit := allow("admin", "compliance", "auditor")
	readEvents := allow("admin", "events", "auditor")
	actOnEvents := allow("admin", "events")
	readAccounts := allow("admin", "support", "auditor")
	ownerOnly := allow() // nobody but the Owner
	readOrders := allow("admin", "finance", "support", "auditor")

	if deps.Staff != nil {
		sh := staffHandlers{store: deps.Staff, messages: deps.Messages, logger: logger}
		staff.GET("/stats", sh.stats) // dashboard counts: any staff member
		staff.GET("/applications", readApplications, sh.list)
		staff.GET("/applications/:ref", readApplications, sh.get)
		staff.POST("/applications/:ref/decision", decideApplications, sh.decide)
		staff.GET("/audit", readAudit, sh.audit)
	}
	if deps.Documents != nil && deps.Private != nil {
		dh := documentHandlers{store: deps.Documents, private: deps.Private, logger: logger}
		staff.GET("/applications/:ref/documents", readApplications, dh.list)
		staff.GET("/applications/:ref/documents/:id", readApplications, dh.open)
	}
	if deps.StaffEvents != nil {
		eh := staffEventHandlers{store: deps.StaffEvents, messages: deps.Messages, logger: logger}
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

	if deps.StaffOrders != nil {
		oh := staffOrderHandlers{store: deps.StaffOrders, logger: logger}
		staff.GET("/orders", readOrders, oh.list)
		staff.GET("/order-stats", readOrders, oh.stats)
		staff.GET("/orders/:ref", readOrders, oh.get)
		readGate := allow("admin", "support", "auditor")
		staff.GET("/gate", readGate, oh.gateEvents)
		staff.GET("/gate/scans", readGate, oh.gateScans)
		staff.GET("/organizers", allow("admin", "compliance", "auditor"), oh.organizers)
	}

	if deps.EventAudit != nil {
		ea := eventAuditHandlers{store: deps.EventAudit, logger: logger}
		staff.GET("/event-audit", readEvents, ea.list)
	}
	if deps.StaffAdmin != nil {
		th := staffAdminHandlers{store: deps.StaffAdmin, logger: logger}
		staff.GET("/team", ownerOnly, th.list)
		staff.POST("/team", ownerOnly, th.setRole)
		staff.POST("/team/:id/signout", ownerOnly, th.signOut)
		staff.GET("/role-changes", ownerOnly, th.changes)
	}

	return r, nil
}
