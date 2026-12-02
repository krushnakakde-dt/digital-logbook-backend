// Package apperr holds the typed errors that services return.
// httpx maps them to HTTP status codes in one place.
package apperr

import (
	"errors"
	"strings"
)

// Kinds of error. Use errors.Is to check them.
var (
	ErrNotFound        = errors.New("not found")
	ErrForbidden       = errors.New("forbidden")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrConflict        = errors.New("conflict")
	ErrTooManyRequests = errors.New("too many requests")
)

// msgErr is an error of a known kind with a message for the user.
type msgErr struct {
	kind error
	msg  string
}

func (e *msgErr) Error() string { return e.msg }
func (e *msgErr) Unwrap() error { return e.kind }

// New returns an error of the given kind with a message the user can read.
func New(kind error, msg string) error { return &msgErr{kind: kind, msg: msg} }

// FieldError is one problem with one input field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError lists problems with the input. It maps to HTTP 422.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		parts = append(parts, f.Field+": "+f.Message)
	}
	return "validation failed: " + strings.Join(parts, "; ")
}

// Add records one field problem.
func (e *ValidationError) Add(field, message string) {
	e.Fields = append(e.Fields, FieldError{Field: field, Message: message})
}

// OrNil returns nil when there are no problems, so callers can write `return v.OrNil()`.
func (e *ValidationError) OrNil() error {
	if e == nil || len(e.Fields) == 0 {
		return nil
	}
	return e
}
