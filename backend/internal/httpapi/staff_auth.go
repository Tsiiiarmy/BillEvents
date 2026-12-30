package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"billevents/backend/internal/accounts"
)

// requireStaff lets a request through only for a signed-in STAFF member.
// It runs after loadUser, which has already read the session cookie.
func requireStaff() gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := currentUser(c)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "sign in to continue"}) // 401: who are you?
			return
		}
		if !accounts.IsStaff(u.Role) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "this account has no staff access"}) // 403: known, not allowed
			return
		}
		// The reviewer's name comes from the ACCOUNT. Whatever name the browser sent is
		// thrown away, so nobody can sign a decision as someone else.
		c.Request.Header.Set("X-Staff-Name", u.Name)
		// Staff screens show personal data: never let a browser or proxy keep a copy.
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

// allow lists the roles that may use a route. The Owner may use every route.
// Least privilege: a route lists only the roles that really need it.
func allow(roles ...string) gin.HandlerFunc {
	ok := map[string]bool{"owner": true}
	for _, r := range roles {
		ok[r] = true
	}
	return func(c *gin.Context) {
		if u, _ := currentUser(c); !ok[u.Role] {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "your role does not allow this"})
			return
		}
		c.Next()
	}
}
