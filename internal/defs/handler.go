package defs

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

// Routes for /api/defs. Admin only.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequireAuth, middleware.RequireRole("admin"))

	r.Get("/logsheets", h.list)
	r.Post("/logsheets", h.create)
	r.Get("/logsheets/{id}", h.get)
	r.Put("/logsheets/{id}", h.update)
	r.Put("/logsheets/{id}/machines", h.setMachines)
	r.Post("/logsheets/{id}/versions", h.newRevision)

	r.Get("/versions/{id}", h.version)
	r.Get("/versions/{id}/check", h.check)
	r.Post("/versions/{id}/publish", h.publish)
	r.Post("/versions/{id}/forms", h.createForm)
	r.Put("/versions/{id}/form-order", h.reorderForms)

	r.Put("/forms/{id}", h.updateForm)
	r.Delete("/forms/{id}", h.deleteForm)
	r.Post("/forms/{id}/fields", h.createField)
	r.Put("/forms/{id}/field-order", h.reorderFields)

	r.Put("/fields/{id}", h.updateField)
	r.Delete("/fields/{id}", h.deleteField)
	return r
}

// call runs fn with the path id and the logged-in user, and writes the result as JSON.
func call[T any](w http.ResponseWriter, r *http.Request, status int, fn func(id int64, p *middleware.Principal) (T, error)) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := fn(id, middleware.PrincipalFrom(r.Context()))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, status, out)
}

// body decodes the request body into a new T.
func body[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var in T
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, r, err)
		return in, false
	}
	return in, true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := ListFilter{Search: q.Get("q"), IncludeInactive: q.Get("include_inactive") == "true"}
	if v := q.Get("plant_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			e := &apperr.ValidationError{}
			e.Add("plant_id", "Must be a number.")
			httpx.Error(w, r, e)
			return
		}
		f.PlantID = &id
	}
	out, err := h.svc.List(r.Context(), f)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, ok := body[LogsheetInput](w, r)
	if !ok {
		return
	}
	out, err := h.svc.Create(r.Context(), middleware.PrincipalFrom(r.Context()), in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	call(w, r, http.StatusOK, func(id int64, _ *middleware.Principal) (LogsheetDetail, error) { return h.svc.Get(r.Context(), id) })
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	in, ok := body[LogsheetInput](w, r)
	if !ok {
		return
	}
	call(w, r, http.StatusOK, func(id int64, p *middleware.Principal) (LogsheetDetail, error) {
		return h.svc.Update(r.Context(), p, id, in)
	})
}

type idsRequest struct {
	MachineIDs []int64 `json:"machine_ids"`
	FormIDs    []int64 `json:"form_ids"`
	FieldIDs   []int64 `json:"field_ids"`
}

func (h *Handler) setMachines(w http.ResponseWriter, r *http.Request) {
	in, ok := body[idsRequest](w, r)
	if !ok {
		return
	}
	call(w, r, http.StatusOK, func(id int64, p *middleware.Principal) (LogsheetDetail, error) {
		return h.svc.SetMachines(r.Context(), p, id, in.MachineIDs)
	})
}

type newRevisionRequest struct {
	FromVersionID int64 `json:"from_version_id"`
}

func (h *Handler) newRevision(w http.ResponseWriter, r *http.Request) {
	in, ok := body[newRevisionRequest](w, r)
	if !ok {
		return
	}
	call(w, r, http.StatusCreated, func(id int64, p *middleware.Principal) (Version, error) {
		return h.svc.NewRevision(r.Context(), p, id, in.FromVersionID)
	})
}

func (h *Handler) version(w http.ResponseWriter, r *http.Request) {
	call(w, r, http.StatusOK, func(id int64, _ *middleware.Principal) (VersionDetail, error) { return h.svc.Version(r.Context(), id) })
}

type checkResponse struct {
	Issues []issueOut `json:"issues"`
}

type issueOut struct {
	Path    string `json:"path"`
	Form    string `json:"form"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (h *Handler) check(w http.ResponseWriter, r *http.Request) {
	call(w, r, http.StatusOK, func(id int64, _ *middleware.Principal) (checkResponse, error) {
		issues, err := h.svc.Check(r.Context(), id)
		out := checkResponse{Issues: []issueOut{}}
		for _, is := range issues {
			out.Issues = append(out.Issues, issueOut{Path: is.Path, Form: is.Form, Field: is.Field, Message: is.Message})
		}
		return out, err
	})
}

func (h *Handler) publish(w http.ResponseWriter, r *http.Request) {
	call(w, r, http.StatusOK, func(id int64, p *middleware.Principal) (VersionDetail, error) {
		return h.svc.Publish(r.Context(), p, id)
	})
}

func (h *Handler) createForm(w http.ResponseWriter, r *http.Request) {
	in, ok := body[FormInput](w, r)
	if !ok {
		return
	}
	call(w, r, http.StatusCreated, func(id int64, p *middleware.Principal) (FormDef, error) {
		return h.svc.CreateForm(r.Context(), p, id, in)
	})
}

func (h *Handler) updateForm(w http.ResponseWriter, r *http.Request) {
	in, ok := body[FormInput](w, r)
	if !ok {
		return
	}
	call(w, r, http.StatusOK, func(id int64, p *middleware.Principal) (FormDef, error) {
		return h.svc.UpdateForm(r.Context(), p, id, in)
	})
}

func (h *Handler) deleteForm(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.DeleteForm(r.Context(), middleware.PrincipalFrom(r.Context()), id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) reorderForms(w http.ResponseWriter, r *http.Request) {
	in, ok := body[idsRequest](w, r)
	if !ok {
		return
	}
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.ReorderForms(r.Context(), middleware.PrincipalFrom(r.Context()), id, in.FormIDs); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) createField(w http.ResponseWriter, r *http.Request) {
	in, ok := body[FieldInput](w, r)
	if !ok {
		return
	}
	call(w, r, http.StatusCreated, func(id int64, p *middleware.Principal) (FieldDef, error) {
		return h.svc.CreateField(r.Context(), p, id, in)
	})
}

func (h *Handler) updateField(w http.ResponseWriter, r *http.Request) {
	in, ok := body[FieldInput](w, r)
	if !ok {
		return
	}
	call(w, r, http.StatusOK, func(id int64, p *middleware.Principal) (FieldDef, error) {
		return h.svc.UpdateField(r.Context(), p, id, in)
	})
}

func (h *Handler) deleteField(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.DeleteField(r.Context(), middleware.PrincipalFrom(r.Context()), id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) reorderFields(w http.ResponseWriter, r *http.Request) {
	in, ok := body[idsRequest](w, r)
	if !ok {
		return
	}
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.ReorderFields(r.Context(), middleware.PrincipalFrom(r.Context()), id, in.FieldIDs); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.NoContent(w)
}
