package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/service"
)

type MessageHandler struct{ svc *service.MessageService }

func NewMessageHandler(svc *service.MessageService) *MessageHandler { return &MessageHandler{svc: svc} }

// Send is POST /v3/messages (v2: /api/v2/message), from the contact forms on dta32.my.id and
// mraditya.my.id: 201 on success, 400 with v2's messages, 429 past 3 per IP per hour.
func (h *MessageHandler) Send(c *gin.Context) {
	var req model.MessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.Error(c, http.StatusBadRequest, "Invalid request body")
		return
	}
	err := h.svc.Send(c, req, ClientIP(c))
	var limited *service.RateLimitedError
	if errors.As(err, &limited) {
		c.Header("Retry-After", strconv.Itoa(int(limited.RetryAfter.Seconds()+0.999)))
		helper.Error(c, http.StatusTooManyRequests, "Too many messages, try again later.")
		return
	}
	if fail(c, err, "", "Error sending message") {
		return
	}
	helper.RespondMessage(c, http.StatusCreated, nil, "Message sent successfully!")
}

// ClientIP prefers Cloudflare's header (every *.dta32.my.id host is proxied), then the first
// X-Forwarded-For hop, then the socket address.
func ClientIP(c *gin.Context) string {
	if ip := strings.TrimSpace(c.GetHeader("CF-Connecting-IP")); ip != "" {
		return ip
	}
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		if ip := strings.TrimSpace(strings.Split(xff, ",")[0]); ip != "" {
			return ip
		}
	}
	return c.RemoteIP()
}
