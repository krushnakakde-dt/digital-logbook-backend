// Package server builds the HTTP router. It wires each module's handler
// to its URL and adds the shared middleware. It holds no business rules.
package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logsheet/internal/auth"
	"logsheet/internal/defs"
	"logsheet/internal/entries"
	"logsheet/internal/importer"
	"logsheet/internal/masters"
	"logsheet/internal/platform/config"
	"logsheet/internal/platform/httpx"
	"logsheet/internal/platform/middleware"
	"logsheet/internal/reports"
	"logsheet/internal/users"
)

// New returns the app's HTTP handler.
func New(cfg config.Config, pool *pgxpool.Pool) http.Handler {
	authSvc := auth.NewService(pool, cfg.SessionTTL)
	mastersSvc := masters.NewService(pool)
	defsSvc := defs.NewService(pool, mastersSvc)
	entriesSvc := entries.NewService(pool, defs.NewLoader(defsSvc), mastersSvc, authSvc, cfg.PlantTZ)
	entriesSvc.SetRecorder(reports.Recorder{})
	entriesH := entries.NewHandler(entriesSvc)
	reportsH := reports.NewHandler(reports.NewService(pool, cfg.PlantTZ, cfg.PlantTZName))

	importH := importer.NewHandler(importer.NewService(defsSvc, mastersSvc))

	r := chi.NewRouter()
	r.Use(middleware.Recover, middleware.Logger, middleware.CSRF, middleware.Session(authSvc))

	r.Route("/api", func(r chi.Router) {
		r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
		})
		r.Mount("/auth", auth.NewHandler(authSvc, cfg.CookieSecure, cfg.PlantTZName).Routes())
		r.Mount("/masters", masters.NewHandler(mastersSvc).Routes())         // login needed, read-only
		r.Mount("/users", users.NewHandler(users.NewService(pool)).Routes()) // admin only
		r.Mount("/defs", defs.NewHandler(defsSvc).Routes())                  // admin only
		r.Mount("/fill", entriesH.FillRoutes())                              // login needed
		r.Mount("/entries", entriesH.EntryRoutes())                          // login; fill: operator; search, reopen, void: admin
		r.Mount("/overview", entriesH.OverviewRoutes())                      // admin only
		r.Mount("/import", importH.Routes())                                 // admin only
		r.Mount("/reports", reportsH.Routes())                               // admin only

		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			httpx.JSON(w, http.StatusNotFound, httpx.ErrorBody{Message: "No such API route."})
		})
	})
	return r
}
