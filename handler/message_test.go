package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestClientIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, c := range []struct{ cf, xff, want string }{
		{"9.9.9.9", "1.1.1.1", "9.9.9.9"},
		{"", "1.1.1.1, 10.0.0.1", "1.1.1.1"},
		{"", "", "192.0.2.1"},
	} {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodPost, "/v3/messages", nil)
		if c.cf != "" {
			ctx.Request.Header.Set("CF-Connecting-IP", c.cf)
		}
		if c.xff != "" {
			ctx.Request.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := ClientIP(ctx); got != c.want {
			t.Errorf("cf=%q xff=%q: got %q want %q", c.cf, c.xff, got, c.want)
		}
	}
}
