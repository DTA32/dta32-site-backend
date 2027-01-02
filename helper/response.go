package helper

import "github.com/gin-gonic/gin"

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
