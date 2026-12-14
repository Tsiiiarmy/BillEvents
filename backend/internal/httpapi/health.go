package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Pinger is anything that can say "I'm reachable".
// The real *pgxpool.Pool has Ping, so it fits. Tests use a fake.
type Pinger interface {
	Ping(ctx context.Context) error
}

// handleHealth builds the /health handler. It's a function that RETURNS a handler,
// so the handler can use db and logger (this is called a closure).
func handleHealth(db Pinger, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Health checks must be fast: never wait more than 2 seconds for the database.
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		now := time.Now().UTC().Format(time.RFC3339)

		if err := db.Ping(ctx); err != nil {
			// Full details go to OUR logs; the caller only learns "down".
			logger.Error("health check: database ping failed", "error", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status":   "unavailable",
				"database": "down",
				"time":     now,
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status":   "ok",
			"database": "ok",
			"time":     now,
		})
	}
}