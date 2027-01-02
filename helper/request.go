package helper

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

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

// BoolParam reads an optional true/false query parameter, false when absent. On a bad value it has
// already answered 400 and returns false as its second result.
func BoolParam(c *gin.Context, name string) (value, ok bool) {
	switch c.Query(name) {
	case "", "false":
		return false, true
	case "true":
		return true, true
	}
	Error(c, 400, name+" must be true or false")
	return false, false
}
