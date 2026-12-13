package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// DefaultMessageOrigins may POST /v3/messages from a browser (MESSAGE_ORIGINS overrides it).
var DefaultMessageOrigins = []string{"https://dta32.my.id", "https://mraditya.my.id"}

// CORS opens every GET to any origin, and POST /v3/messages to messageOrigins only.
func CORS(messageOrigins []string) gin.HandlerFunc {
	if len(messageOrigins) == 0 {
		messageOrigins = DefaultMessageOrigins
	}
	return func(c *gin.Context) {
		if c.Request.URL.Path == "/v3/messages" {
			origin := c.GetHeader("Origin")
			c.Header("Vary", "Origin")
			for _, o := range messageOrigins {
				if origin == o {
					c.Header("Access-Control-Allow-Origin", origin)
					c.Header("Access-Control-Allow-Methods", "POST, OPTIONS")
					c.Header("Access-Control-Allow-Headers", "Content-Type")
					c.Header("Access-Control-Max-Age", "86400")
				}
			}
		} else if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodOptions {
			c.Header("Access-Control-Allow-Origin", "*")
			c.Header("Access-Control-Allow-Methods", "GET")
			c.Header("Access-Control-Allow-Headers", "Content-Type")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
