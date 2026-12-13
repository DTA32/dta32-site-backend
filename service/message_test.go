package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dta32/dta32-site-backend/model"
)

func str(s string) *string { return &s }

func TestValidateMessage(t *testing.T) {
	cases := []struct {
		req  model.MessageRequest
		want string
	}{
		{model.MessageRequest{Name: str("Radit"), Email: str("a@b.co"), Content: str("hi")}, ""},
		{model.MessageRequest{Email: str("a@b.co"), Content: str("hi")}, "One or more field is empty!"},
		{model.MessageRequest{Name: str("  "), Email: str("a@b.co"), Content: str("hi")}, "One or more field is empty!"},
		{model.MessageRequest{Name: str("Radit"), Email: str("not-an-email"), Content: str("hi")}, "Email is not valid!"},
		{model.MessageRequest{Name: str(strings.Repeat("x", 101)), Email: str("a@b.co"), Content: str("hi")}, "Field too long"},
		{model.MessageRequest{Name: str("Radit"), Email: str("a@b.co"), Content: str(strings.Repeat("é", 5000))}, ""},
		{model.MessageRequest{Name: str("Radit"), Email: str("a@b.co"), Content: str(strings.Repeat("é", 5001))}, "Field too long"},
	}
	for i, c := range cases {
		if _, got := ValidateMessage(c.req); got != c.want {
			t.Errorf("case %d: got %q, want %q", i, got, c.want)
		}
	}
}

func TestSendRejectsInvalidBeforeTouchingTheDatabase(t *testing.T) {
	s := NewMessageService(nil, nil) // a nil repository would panic if reached
	err := s.Send(context.Background(), model.MessageRequest{Name: str("x"), Email: str("bad"), Content: str("y")}, "1.2.3.4")
	var input *InputError
	if !errors.As(err, &input) || input.Msg != "Email is not valid!" {
		t.Fatalf("got %v", err)
	}
}
