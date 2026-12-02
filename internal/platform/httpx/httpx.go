// Package httpx has small HTTP helpers: JSON in and out, and the one place
// where typed errors become HTTP status codes.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"logsheet/internal/platform/apperr"
)

// ErrorBody is the JSON body of every error response.
type ErrorBody struct {
	Message string              `json:"message"`
	Errors  []apperr.FieldError `json:"errors,omitempty"`
}

// JSON writes v as JSON with the given status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// NoContent writes 204.
func NoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// maxBody limits JSON request bodies. File uploads use their own limit.
const maxBody = 1 << 20

// Decode reads a JSON body into dst. Unknown fields are refused.
// A bad body becomes a 400 error.
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return &badRequest{"the request body is empty"}
		}
		return &badRequest{fmt.Sprintf("the request body is not valid JSON: %v", err)}
	}
	return nil
}

type badRequest struct{ msg string }

func (e *badRequest) Error() string { return e.msg }

// Error writes err as a JSON error with the right status code.
// Unknown errors become 500, and the real error is logged, not sent.
func Error(w http.ResponseWriter, r *http.Request, err error) {
	var ve *apperr.ValidationError
	var br *badRequest
	switch {
	case errors.As(err, &ve):
		JSON(w, http.StatusUnprocessableEntity, ErrorBody{Message: "Please check the fields.", Errors: ve.Fields})
	case errors.As(err, &br):
		JSON(w, http.StatusBadRequest, ErrorBody{Message: br.msg})
	case errors.Is(err, apperr.ErrUnauthorized):
		JSON(w, http.StatusUnauthorized, ErrorBody{Message: err.Error()})
	case errors.Is(err, apperr.ErrForbidden):
		JSON(w, http.StatusForbidden, ErrorBody{Message: err.Error()})
	case errors.Is(err, apperr.ErrNotFound):
		JSON(w, http.StatusNotFound, ErrorBody{Message: err.Error()})
	case errors.Is(err, apperr.ErrConflict):
		JSON(w, http.StatusConflict, ErrorBody{Message: err.Error()})
	case errors.Is(err, apperr.ErrTooManyRequests):
		JSON(w, http.StatusTooManyRequests, ErrorBody{Message: err.Error()})
	default:
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		JSON(w, http.StatusInternalServerError, ErrorBody{Message: "Something went wrong on the server."})
	}
}
