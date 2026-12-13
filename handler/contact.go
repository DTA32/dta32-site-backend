package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/service"
)

type ContactHandler struct{ svc *service.ContactService }

func NewContactHandler(svc *service.ContactService) *ContactHandler { return &ContactHandler{svc: svc} }

// List is GET /v3/contacts (v2: /api/v2/contact).
func (h *ContactHandler) List(c *gin.Context) {
	list, err := h.svc.List(c)
	if fail(c, err, "", errDatabase) {
		return
	}
	c.Header("Cache-Control", siteCache)
	helper.Respond(c, http.StatusOK, list)
}
