package reports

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

// Routes for /api/reports. Admin only.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequireAuth, middleware.RequireRole("admin"))
	r.Get("/{name}", h.run)
	return r
}

func idParam(r *http.Request, key string) (*int64, error) {
	s := r.URL.Query().Get(key)
	if s == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		v := &apperr.ValidationError{}
		v.Add(key, "Not a valid id.")
		return nil, v
	}
	return &n, nil
}

func (h *Handler) run(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := Filter{From: q.Get("from"), To: q.Get("to"), GroupBy: q.Get("group_by"), Parameter: q.Get("parameter")}
	var err error
	if f.PlantID, err = idParam(r, "plant_id"); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if f.MachineID, err = idParam(r, "machine_id"); err != nil {
		httpx.Error(w, r, err)
		return
	}
	name := chi.URLParam(r, "name")
	rep, err := h.svc.Run(r.Context(), name, f)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if q.Get("format") == "xlsx" {
		b, err := XLSX(rep)
		if err != nil {
			httpx.Error(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`-`+rep.From+`-`+rep.To+`.xlsx"`)
		_, _ = w.Write(b)
		return
	}
	httpx.JSON(w, http.StatusOK, rep)
}
