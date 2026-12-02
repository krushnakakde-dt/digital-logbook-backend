package entries

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/httpx"
	"logsheet/internal/platform/middleware"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// FillRoutes for /api/fill (operator pages).
func (h *Handler) FillRoutes() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequireAuth)
	r.Get("/setup", h.setup)
	r.Get("/today", h.today)
	r.Get("/history", h.history)
	return r
}

// EntryRoutes for /api/entries.
func (h *Handler) EntryRoutes() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequireAuth)
	r.Post("/open", h.open)
	r.Get("/{id}", h.get)
	r.Get("/{id}/log", h.log)
	r.Get("/{id}/export", h.export)
	r.Group(func(r chi.Router) {
		r.Use(middleware.RequireRole("admin"))
		r.Get("/", h.search)
		r.Post("/{id}/reopen", h.reopen)
		r.Post("/{id}/void", h.void)
	})
	r.Group(func(r chi.Router) {
		r.Use(middleware.RequireRole("operator"))
		r.Put("/{id}", h.save)
		r.Post("/{id}/submit", h.submit)
	})
	return r
}

// OverviewRoutes for /api/overview. Admin only.
func (h *Handler) OverviewRoutes() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequireAuth, middleware.RequireRole("admin"))
	r.Get("/", h.overview)
	return r
}

func principal(r *http.Request) *middleware.Principal { return middleware.PrincipalFrom(r.Context()) }

func (h *Handler) setup(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Setup(r.Context(), principal(r))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func queryID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	if err != nil || id <= 0 {
		v := &apperr.ValidationError{}
		v.Add(name, "Choose one.")
		return 0, v
	}
	return id, nil
}

func (h *Handler) today(w http.ResponseWriter, r *http.Request) {
	machineID, err := queryID(r, "machine_id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	shiftID, err := queryID(r, "shift_id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := h.svc.Today(r.Context(), principal(r), machineID, shiftID, r.URL.Query().Get("date"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	out, err := h.svc.History(r.Context(), principal(r), days)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) open(w http.ResponseWriter, r *http.Request) {
	var in OpenInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := h.svc.Open(r.Context(), principal(r), in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := h.svc.Get(r.Context(), principal(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var in SaveInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := h.svc.Save(r.Context(), principal(r), id, in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) submit(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var in SubmitInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := h.svc.Submit(r.Context(), principal(r), id, in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// optID reads an optional positive id from the query string.
func optID(r *http.Request, name string, v *apperr.ValidationError) *int64 {
	s := r.URL.Query().Get(name)
	if s == "" {
		return nil
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		v.Add(name, "Must be a positive number.")
		return nil
	}
	return &id
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	v := &apperr.ValidationError{}
	f := SearchFilter{
		PlantID: optID(r, "plant_id", v), LogsheetID: optID(r, "logsheet_id", v), MachineID: optID(r, "machine_id", v),
		ShiftID: optID(r, "shift_id", v), OperatorID: optID(r, "operator_id", v),
		Status: q.Get("status"), DateFrom: q.Get("date_from"), DateTo: q.Get("date_to"),
	}
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	f.Offset, _ = strconv.Atoi(q.Get("offset"))
	if err := v.OrNil(); err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := h.svc.Search(r.Context(), f)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) log(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := h.svc.Log(r.Context(), principal(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) withReason(w http.ResponseWriter, r *http.Request, fn func(id int64, in ReasonInput) (EntryDetail, error)) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var in ReasonInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := fn(id, in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) reopen(w http.ResponseWriter, r *http.Request) {
	h.withReason(w, r, func(id int64, in ReasonInput) (EntryDetail, error) {
		return h.svc.Reopen(r.Context(), principal(r), id, in)
	})
}

func (h *Handler) void(w http.ResponseWriter, r *http.Request) {
	h.withReason(w, r, func(id int64, in ReasonInput) (EntryDetail, error) {
		return h.svc.Void(r.Context(), principal(r), id, in)
	})
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	plantID, err := queryID(r, "plant_id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, err := h.svc.Overview(r.Context(), plantID, r.URL.Query().Get("date"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// export sends one entry as an Excel file. The same access rules as viewing it.
func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	d, err := h.svc.Get(r.Context(), principal(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	b, err := ExcelBytes(d)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	name := fmt.Sprintf("%s-%s-%s-S%s.xlsx", d.LogsheetCode, d.MachineCode, d.EntryDate, d.ShiftCode)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(b)
}
