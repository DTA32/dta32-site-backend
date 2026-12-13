// Package middleware holds gin middleware: bearer tokens, CORS and request logging.
package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
)

// RequireToken checks a static bearer token. envName is only used in the 503 message.
// Apple Music Presence uses WRITE_TOKEN; the iPhone shortcut has its own LIBRARY_SYNC_TOKEN, so
// revoking the one stored in plain text on the phone never breaks the Mac app.
func RequireToken(token, envName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if token == "" {
			helper.Error(c, http.StatusServiceUnavailable, "writes disabled: "+envName+" not set")
			return
		}
		got := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			helper.Error(c, http.StatusUnauthorized, "invalid token")
			return
		}
		c.Next()
	}
}
