// Package middleware has the HTTP middleware: logging, panic recovery,
// session loading, login and role checks, and a simple CSRF guard.
package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"runtime/debug"
	"slices"
	"time"

	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/httpx"
)

// SessionCookie is the name of the HttpOnly session cookie.
const SessionCookie = "ls_session"

// CSRFHeader must be sent on every POST, PUT, PATCH and DELETE.
// A plain HTML form on another site cannot set it, so this blocks CSRF.
// The frontend client sends it on every call.
const CSRFHeader = "X-Requested-With"

// Principal is the logged-in user, as other packages see it.
type Principal struct {
	UserID     int64
	Username   string
	FullName   string
	Role       string
	PlantID    *int64
	EmployeeID *int64
}

// IsAdmin is true for the admin role.
func (p *Principal) IsAdmin() bool { return p != nil && p.Role == "admin" }

type ctxKey int

const (
	principalKey ctxKey = iota
	tokenKey
)

// PrincipalFrom returns the logged-in user, or nil.
func PrincipalFrom(ctx context.Context) *Principal {
	p, _ := ctx.Value(principalKey).(*Principal)
	return p
}

// TokenFrom returns the raw session token from the cookie, or "".
func TokenFrom(ctx context.Context) string {
	t, _ := ctx.Value(tokenKey).(string)
	return t
}

// WithPrincipal puts a user into the context. Used by Session and by tests.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// SessionLoader finds the user for a session token.
// It returns apperr.ErrUnauthorized when the token is unknown or expired.
type SessionLoader interface {
	PrincipalForToken(ctx context.Context, token string) (*Principal, error)
}

// Session reads the session cookie and, if it is valid, puts the user in the context.
// It never blocks a request; RequireAuth does that.
func Session(loader SessionLoader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(SessionCookie)
			if err != nil || c.Value == "" {
				next.ServeHTTP(w, r)
				return
			}
			ctx := context.WithValue(r.Context(), tokenKey, c.Value)
			p, err := loader.PrincipalForToken(ctx, c.Value)
			if err == nil && p != nil {
				ctx = WithPrincipal(ctx, p)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireAuth refuses the request with 401 if nobody is logged in.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if PrincipalFrom(r.Context()) == nil {
			httpx.Error(w, r, apperr.New(apperr.ErrUnauthorized, "Please log in."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole refuses the request with 403 unless the user has one of the roles.
// Use it after RequireAuth.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := PrincipalFrom(r.Context())
			if p == nil {
				httpx.Error(w, r, apperr.New(apperr.ErrUnauthorized, "Please log in."))
				return
			}
			if !slices.Contains(roles, p.Role) {
				httpx.Error(w, r, apperr.New(apperr.ErrForbidden, "You are not allowed to do this."))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CSRF refuses writes that do not carry the CSRFHeader.
func CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if r.Header.Get(CSRFHeader) == "" {
				httpx.Error(w, r, apperr.New(apperr.ErrForbidden, "Missing "+CSRFHeader+" header."))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Logger logs one line per request. It never logs cookies or bodies.
func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		attrs := []any{"method", r.Method, "path", r.URL.Path, "status", sw.status, "ms", time.Since(start).Milliseconds()}
		if p := PrincipalFrom(r.Context()); p != nil {
			attrs = append(attrs, "user", p.Username)
		}
		slog.InfoContext(r.Context(), "http", attrs...)
	})
}

// Recover turns a panic into a 500 and logs the stack.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.ErrorContext(r.Context(), "panic", "value", v, "stack", string(debug.Stack()))
				httpx.JSON(w, http.StatusInternalServerError, httpx.ErrorBody{Message: "Something went wrong on the server."})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
