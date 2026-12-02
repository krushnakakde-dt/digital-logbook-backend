package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"logsheet/internal/platform/middleware"
)

// TestHTTPFlow checks login, me and logout over real HTTP with a cookie jar.
func TestHTTPFlow(t *testing.T) {
	s := newTestService(t)
	u := makeUser(t, s, "secret-123")

	r := chi.NewRouter()
	r.Use(middleware.CSRF, middleware.Session(s))
	r.Mount("/api/auth", NewHandler(s, false, "Asia/Kolkata").Routes())
	srv := httptest.NewServer(r)
	defer srv.Close()

	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 10 * time.Second}

	do := func(method, path, body string, csrf bool) *http.Response {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if csrf {
			req.Header.Set(middleware.CSRFHeader, "logsheet")
		}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}

	if res := do("GET", "/api/auth/me", "", false); res.StatusCode != 401 {
		t.Fatalf("me before login: want 401, got %d", res.StatusCode)
	}

	body := `{"username":"` + u.Username + `","password":"secret-123"}`
	if res := do("POST", "/api/auth/login", body, false); res.StatusCode != 403 {
		t.Fatalf("login without CSRF header: want 403, got %d", res.StatusCode)
	}

	res := do("POST", "/api/auth/login", body, true)
	if res.StatusCode != 200 {
		t.Fatalf("login: want 200, got %d", res.StatusCode)
	}
	var cookie *http.Cookie
	for _, ck := range res.Cookies() {
		if ck.Name == middleware.SessionCookie {
			cookie = ck
		}
	}
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie must be HttpOnly + SameSite=Lax: %+v", cookie)
	}

	res = do("GET", "/api/auth/me", "", false)
	if res.StatusCode != 200 {
		t.Fatalf("me: want 200, got %d", res.StatusCode)
	}
	var me map[string]any
	_ = json.NewDecoder(res.Body).Decode(&me)
	if me["username"] != u.Username || me["role"] != "admin" || me["time_zone"] != "Asia/Kolkata" {
		t.Fatalf("me body: %v", me)
	}

	if res := do("POST", "/api/auth/logout", "", true); res.StatusCode != 204 {
		t.Fatalf("logout: want 204, got %d", res.StatusCode)
	}
	if res := do("GET", "/api/auth/me", "", false); res.StatusCode != 401 {
		t.Fatalf("me after logout: want 401, got %d", res.StatusCode)
	}

	bad := `{"username":"` + u.Username + `","password":"wrong-pass"}`
	if res := do("POST", "/api/auth/login", bad, true); res.StatusCode != 401 {
		t.Fatalf("wrong password: want 401, got %d", res.StatusCode)
	}
	if res := do("POST", "/api/auth/login", `{"username":"","password":""}`, true); res.StatusCode != 422 {
		t.Fatalf("empty fields: want 422, got %d", res.StatusCode)
	}
}
