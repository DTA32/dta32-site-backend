package service

import "errors"

// ErrNotFound means the requested item doesn't exist (handlers answer 404).
var ErrNotFound = errors.New("not found")

// InputError is a problem with the request itself (handlers answer 400 with its message).
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

func inputErr(msg string) error { return &InputError{Msg: msg} }
