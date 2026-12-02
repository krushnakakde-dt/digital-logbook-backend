package httpx

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"logsheet/internal/platform/apperr"
)

// PathID reads a positive int64 from a URL path parameter. A bad value is 404.
func PathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.New(apperr.ErrNotFound, "Not found.")
	}
	return id, nil
}
