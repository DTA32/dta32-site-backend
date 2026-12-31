package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/service"
)

type MovieHandler struct{ svc *service.MovieService }

func NewMovieHandler(svc *service.MovieService) *MovieHandler { return &MovieHandler{svc: svc} }

// List is GET /v3/movies?page=1&limit=20.
func (h *MovieHandler) List(c *gin.Context) {
	page, ok := helper.IntParam(c, "page", 1, 1, 100000)
	if !ok {
		return
	}
	limit, ok := helper.IntParam(c, "limit", 20, 1, 50)
	if !ok {
		return
	}
	list, err := h.svc.List(c, page, limit)
	if fail(c, err, "", errDatabase) {
		return
	}
	c.Header("Cache-Control", siteCache)
	helper.Respond(c, http.StatusOK, list)
}
