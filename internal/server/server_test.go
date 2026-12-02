package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"logsheet/internal/platform/config"
	"logsheet/internal/platform/dbtest"
)

// TestRoutesMounted makes sure every API area answers (401 without a login), not 404.
// It catches a module that was written but never wired into the router.
func TestRoutesMounted(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	h := New(config.Config{SessionTTL: time.Hour, PlantTZ: loc, PlantTZName: "Asia/Kolkata"}, dbtest.Pool(t))
	for _, path := range []string{
		"/api/auth/me", "/api/masters/plants", "/api/users", "/api/defs/logsheets",
		"/api/fill/setup", "/api/entries", "/api/entries/1", "/api/entries/1/log", "/api/overview?plant_id=1",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: want 401 (route exists, login needed), got %d", path, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("/api/health: want 200, got %d", rec.Code)
	}
}
