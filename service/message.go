package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/repository"
)

// RateLimitedError means the client IP already sent its 3 messages this hour (decision D26).
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("rate limited, retry in %s", e.RetryAfter.Round(time.Second))
}

// MessageService handles the contact forms on dta32.my.id and mraditya.my.id.
type MessageService struct {
	repo    *repository.MessageRepository
	limiter *helper.RateLimiter // nil = unlimited
}

func NewMessageService(repo *repository.MessageRepository, limiter *helper.RateLimiter) *MessageService {
	return &MessageService{repo: repo, limiter: limiter}
}

// Same pattern as v2's MessageForm check.
var emailRe = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)

// Send validates, applies the per-IP limit (only valid messages count) and stores the message.
func (s *MessageService) Send(ctx context.Context, req model.MessageRequest, clientIP string) error {
	m, msg := ValidateMessage(req)
	if msg != "" {
		return inputErr(msg)
	}
	if s.limiter != nil {
		if ok, wait := s.limiter.Allow(clientIP, time.Now()); !ok {
			return &RateLimitedError{RetryAfter: wait}
		}
	}
	return s.repo.Insert(ctx, m)
}

// ValidateMessage trims the fields and returns v2's error messages, plus length limits.
func ValidateMessage(req model.MessageRequest) (model.Message, string) {
	trim := func(p *string) string {
		if p == nil {
			return ""
		}
		return strings.TrimSpace(*p)
	}
	m := model.Message{Name: trim(req.Name), Email: trim(req.Email), Content: trim(req.Content)}
	switch {
	case m.Name == "" || m.Email == "" || m.Content == "":
		return m, "One or more field is empty!"
	case utf8.RuneCountInString(m.Name) > 100 || len(m.Email) > 254 || utf8.RuneCountInString(m.Content) > 5000:
		return m, "Field too long"
	case !emailRe.MatchString(m.Email):
		return m, "Email is not valid!"
	}
	return m, ""
}
