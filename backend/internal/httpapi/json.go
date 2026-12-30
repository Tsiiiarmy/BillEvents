package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

// 64 KB is plenty for a form. Without a limit, one person could send 1 GB and eat our memory.
const maxBodyBytes = 64 << 10

// decodeJSON reads the body into dst. On any problem it answers the client and returns false.
func decodeJSON(c *gin.Context, dst any) bool {
	// Requiring JSON also forces browsers to do a CORS preflight (an extra CSRF defence).
	if c.ContentType() != "application/json" {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "Content-Type must be application/json"})
		return false
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields() // {"status":"approved"} is refused, not silently ignored

	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
		case errors.Is(err, io.EOF):
			c.JSON(http.StatusBadRequest, gin.H{"error": "request body is empty"})
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON: " + err.Error()})
		}
		return false
	}
	return true
}
