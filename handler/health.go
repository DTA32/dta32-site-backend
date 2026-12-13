package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/service"
)

type HealthHandler struct{ svc *service.HealthService }

func NewHealthHandler(svc *service.HealthService) *HealthHandler { return &HealthHandler{svc: svc} }

// Health is GET /healthz: 503 when the database is down, else the Last.fm forwarder's state.
func (h *HealthHandler) Health(c *gin.Context) {
	res, err := h.svc.Check(c)
	if err != nil {
		helper.Error(c, http.StatusServiceUnavailable, "db down")
		return
	}
	helper.Respond(c, http.StatusOK, res)
}
