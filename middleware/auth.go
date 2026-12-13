// Package middleware holds gin middleware: bearer tokens, CORS and request logging.
package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
)

// RequireToken checks a static bearer token. envName is only used in the 503 message.
// Apple Music Presence uses WRITE_TOKEN; the phones (iPhone shortcut, Android Pano Scrobbler)
// share LIBRARY_SYNC_TOKEN, so revoking the one stored on a phone never breaks the Mac app.
func RequireToken(token, envName string) gin.HandlerFunc {
	return requireToken(token, envName, helper.Error)
}

// RequireListenBrainzToken is RequireToken for the ListenBrainz routes: it accepts
// "Authorization: Token <token>" and answers errors in ListenBrainz's {code, error} shape.
func RequireListenBrainzToken(token, envName string) gin.HandlerFunc {
	return requireToken(token, envName, func(c *gin.Context, code int, msg string) {
		c.AbortWithStatusJSON(code, gin.H{"code": code, "error": msg})
	})
}

func requireToken(token, envName string, fail func(*gin.Context, int, string)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if token == "" {
			fail(c, http.StatusServiceUnavailable, "writes disabled: "+envName+" not set")
			return
		}
		if !helper.TokenMatches(c.GetHeader("Authorization"), token) {
			fail(c, http.StatusUnauthorized, "invalid token")
			return
		}
		c.Next()
	}
}
