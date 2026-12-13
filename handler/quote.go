package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/service"
)

type QuoteHandler struct{ svc *service.QuoteService }

func NewQuoteHandler(svc *service.QuoteService) *QuoteHandler { return &QuoteHandler{svc: svc} }

// List is GET /v3/quotes (v2: /api/v2/quote).
func (h *QuoteHandler) List(c *gin.Context) {
	list, err := h.svc.List(c)
	if fail(c, err, "", errDatabase) {
		return
	}
	c.Header("Cache-Control", siteCache)
	helper.Respond(c, http.StatusOK, list)
}
