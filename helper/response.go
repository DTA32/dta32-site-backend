package helper

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

// Every /v3 response body is {"data": ..., "message": ...} (decision D22). Success or failure is
// the HTTP status code; there is no status field.
type envelope struct {
	Data    any     `json:"data"`
	Message *string `json:"message"`
}

// Respond writes data with a null message.
func Respond(c *gin.Context, code int, data any) {
	c.JSON(code, envelope{Data: data})
}

// RespondMessage writes data with a message, e.g. 201 "Message sent successfully!".
func RespondMessage(c *gin.Context, code int, data any, msg string) {
	c.JSON(code, envelope{Data: data, Message: &msg})
}

// Error aborts with data null and msg.
func Error(c *gin.Context, code int, msg string) {
	c.AbortWithStatusJSON(code, envelope{Message: &msg})
}

// IntParam reads an optional integer query parameter within [min, max]. On a bad value it has
// already answered 400 and returns false.
func IntParam(c *gin.Context, name string, def, min, max int) (int, bool) {
	s := c.Query(name)
	if s == "" {
		return def, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < min || n > max {
		Error(c, 400, name+" must be between "+strconv.Itoa(min)+" and "+strconv.Itoa(max))
		return 0, false
	}
	return n, true
}
