package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/service"
)

type VinylHandler struct{ svc *service.VinylService }

func NewVinylHandler(svc *service.VinylService) *VinylHandler { return &VinylHandler{svc: svc} }

// List is GET /v3/vinyls.
func (h *VinylHandler) List(c *gin.Context) {
	data, err := h.svc.Shelf(c)
	if fail(c, err, "", errDatabase) {
		return
	}
	c.Header("Cache-Control", siteCache)
	helper.Respond(c, http.StatusOK, data)
}
