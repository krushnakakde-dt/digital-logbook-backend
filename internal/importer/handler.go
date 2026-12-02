package importer

import (
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"logsheet/internal/platform/httpx"
	"logsheet/internal/platform/middleware"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Routes for /api/import. Admin only.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequireAuth, middleware.RequireRole("admin"))
	r.Post("/preview", h.preview)
	r.Post("/apply", h.apply)
	return r
}

const maxFile = 10 << 20

// upload reads the multipart form: the file, the plant and (apply) the chosen logsheets.
func upload(w http.ResponseWriter, r *http.Request) (data []byte, plant string, only []string, err error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFile+1<<20)
	if err = r.ParseMultipartForm(maxFile); err != nil {
		return nil, "", nil, badFile("Send the .xlsx file as a form upload, at most 10 MB.")
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		return nil, "", nil, badFile("Choose a file.")
	}
	defer f.Close()
	if data, err = io.ReadAll(io.LimitReader(f, maxFile)); err != nil {
		return nil, "", nil, badFile("The file could not be read.")
	}
	plant = r.FormValue("plant")
	for _, c := range strings.Split(r.FormValue("logsheets"), ",") {
		if c = strings.TrimSpace(c); c != "" {
			only = append(only, c)
		}
	}
	return data, plant, only, nil
}

func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	data, plant, _, err := upload(w, r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := h.svc.Preview(r.Context(), middleware.PrincipalFrom(r.Context()), data, plant)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) apply(w http.ResponseWriter, r *http.Request) {
	data, plant, only, err := upload(w, r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := h.svc.Apply(r.Context(), middleware.PrincipalFrom(r.Context()), data, plant, only)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}
