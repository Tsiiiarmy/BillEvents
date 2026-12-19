package httpapi

import (
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// corsMiddleware tells browsers which websites may call this API.
func corsMiddleware(origins []string) gin.HandlerFunc {
	return cors.New(cors.Config{
		AllowOrigins: origins,                 // the guest list, from config
		AllowMethods: []string{"GET", "POST"}, // add PATCH/DELETE when we need them
		AllowHeaders: []string{"Content-Type", "Authorization", "X-Staff-Name"},
		MaxAge:       12 * time.Hour, // browsers cache the answer, so fewer preflights (faster)
	})
}