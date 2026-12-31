package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/service"
)

type BookHandler struct{ svc *service.BookService }

func NewBookHandler(svc *service.BookService) *BookHandler { return &BookHandler{svc: svc} }

// List is GET /v3/books?shelf=.
func (h *BookHandler) List(c *gin.Context) {
	data, err := h.svc.List(c, c.Query("shelf"))
	if fail(c, err, "", errDatabase) {
		return
	}
	c.Header("Cache-Control", siteCache)
	helper.Respond(c, http.StatusOK, data)
}
