package auth

import (
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"logsheet/internal/platform/httpx"
	"logsheet/internal/platform/middleware"
)

// Handler serves /api/auth.
type Handler struct {
	svc          *Service
	cookieSecure bool
	timeZone     string
}

func NewHandler(svc *Service, cookieSecure bool, timeZone string) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure, timeZone: timeZone}
}

// Routes: POST /login is public. POST /logout and GET /me need a session.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/login", h.login)
	r.Group(func(r chi.Router) {
		r.Use(middleware.RequireAuth)
		r.Post("/logout", h.logout)
		r.Get("/me", h.me)
	})
	return r
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// meResponse is the logged-in user plus app settings the frontend needs.
type meResponse struct {
	User
	TimeZone string `json:"time_zone"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	sess, err := h.svc.Login(r.Context(), req.Username, req.Password, ClientInfo{IP: clientIP(r), UserAgent: r.UserAgent()})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	http.SetCookie(w, h.cookie(sess.Token, sess.ExpiresAt))
	httpx.JSON(w, http.StatusOK, meResponse{User: sess.User, TimeZone: h.timeZone})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Logout(r.Context(), middleware.TokenFrom(r.Context())); err != nil {
		httpx.Error(w, r, err)
		return
	}
	c := h.cookie("", time.Unix(0, 0))
	c.MaxAge = -1
	http.SetCookie(w, c)
	httpx.NoContent(w)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	u, err := h.svc.Me(r.Context(), middleware.TokenFrom(r.Context()))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, meResponse{User: u, TimeZone: h.timeZone})
}

func (h *Handler) cookie(value string, expires time.Time) *http.Cookie {
	return &http.Cookie{
		Name:     middleware.SessionCookie,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
