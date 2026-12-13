package model

import "time"

// MessageRequest is POST /v3/messages' body. Pointers tell a missing field from an empty one.
type MessageRequest struct {
	Name    *string `json:"name"`
	Email   *string `json:"email"`
	Content *string `json:"content"`
}

// Message is one contact-form message, validated and trimmed.
type Message struct {
	Name      string
	Email     string
	Content   string
	CreatedAt time.Time // zero = now
}
