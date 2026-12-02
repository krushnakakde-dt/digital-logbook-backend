package masters

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/httpx"
	"logsheet/internal/platform/middleware"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Routes for /api/masters. Every route needs a login. All routes are read-only.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequireAuth)
	r.Get("/plants", h.plants)
	r.Get("/machines", h.machines)
	r.Get("/shifts", h.shifts)
	r.Get("/employees", h.employees)
	r.Get("/lists", h.lists)
	r.Get("/lists/{code}/items", h.items)
	return r
}

// filter reads ?plant_id= and ?include_inactive=true.
func filter(r *http.Request) (Filter, error) {
	var f Filter
	if v := r.URL.Query().Get("plant_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			v := &apperr.ValidationError{}
			v.Add("plant_id", "Must be a positive number.")
			return f, v
		}
		f.PlantID = &id
	}
	f.IncludeInactive = r.URL.Query().Get("include_inactive") == "true"
	return f, nil
}

func list[T any](w http.ResponseWriter, r *http.Request, fn func(*middleware.Principal, Filter) ([]T, error)) {
	f, err := filter(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := fn(middleware.PrincipalFrom(r.Context()), f)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) plants(w http.ResponseWriter, r *http.Request) {
	list(w, r, func(p *middleware.Principal, f Filter) ([]Plant, error) { return h.svc.Plants(r.Context(), p, f) })
}

func (h *Handler) machines(w http.ResponseWriter, r *http.Request) {
	list(w, r, func(p *middleware.Principal, f Filter) ([]Machine, error) { return h.svc.Machines(r.Context(), p, f) })
}

func (h *Handler) shifts(w http.ResponseWriter, r *http.Request) {
	list(w, r, func(p *middleware.Principal, f Filter) ([]Shift, error) { return h.svc.Shifts(r.Context(), p, f) })
}

func (h *Handler) employees(w http.ResponseWriter, r *http.Request) {
	list(w, r, func(p *middleware.Principal, f Filter) ([]Employee, error) { return h.svc.Employees(r.Context(), p, f) })
}

func (h *Handler) lists(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Lists(r.Context())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) items(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	list(w, r, func(p *middleware.Principal, f Filter) ([]Item, error) { return h.svc.Items(r.Context(), p, code, f) })
}
