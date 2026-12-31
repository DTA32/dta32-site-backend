// Package handler holds the HTTP handlers, one file per domain (blog, contact, quote,
// message, book, movie, vinyl, photo, health). Handlers parse the request, call their service and map its errors to status
// codes; responses use helper.Respond's {data, message} envelope.
package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/service"
)

// fail maps a service error to a response and reports whether there was one: InputError → 400,
// ErrNotFound → 404 (with notFound as the message), anything else → 500 with msg500.
func fail(c *gin.Context, err error, notFound, msg500 string) bool {
	if err == nil {
		return false
	}
	var input *service.InputError
	switch {
	case errors.As(err, &input):
		helper.Error(c, http.StatusBadRequest, input.Msg)
	case errors.Is(err, service.ErrNotFound):
		if notFound == "" {
			notFound = err.Error()
		}
		helper.Error(c, http.StatusNotFound, notFound)
	default:
		slog.Error("request failed", "path", c.Request.URL.Path, "err", err)
		helper.Error(c, http.StatusInternalServerError, msg500)
	}
	return true
}

const errDatabase = "Error fetching data from database"
