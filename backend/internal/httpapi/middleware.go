package httpapi

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

// requestLogger writes one structured log line per request.
// It replaces Gin's built-in Logger so all our logs share one format.

func requestLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next() // run the rest: other middleware, then the handler

		logger.Info("request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path, // path only: query strings can hold secrets
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", c.ClientIP(),
		)
	}
}
