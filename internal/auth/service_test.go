package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/dbtest"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	return NewService(dbtest.Pool(t), time.Hour)
}

func makeUser(t *testing.T, s *Service, password string) User {
	t.Helper()
	u, err := s.CreateAdmin(context.Background(), dbtest.Name("u"), "Test Admin", password)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

func TestLoginLogout(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	u := makeUser(t, s, "secret-123")

	sess, err := s.Login(ctx, u.Username, "secret-123", ClientInfo{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if sess.Token == "" || sess.User.ID != u.ID || sess.User.Role != "admin" {
		t.Fatalf("bad session: %+v", sess)
	}

	me, err := s.Me(ctx, sess.Token)
	if err != nil || me.ID != u.ID {
		t.Fatalf("me: %v %+v", err, me)
	}

	if err := s.Logout(ctx, sess.Token); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := s.Me(ctx, sess.Token); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Fatalf("after logout want unauthorized, got %v", err)
	}
}

func TestLoginUsernameIgnoresCase(t *testing.T) {
	s := newTestService(t)
	u := makeUser(t, s, "secret-123")
	if _, err := s.Login(context.Background(), "  "+toUpper(u.Username)+" ", "secret-123", ClientInfo{}); err != nil {
		t.Fatalf("login with other case: %v", err)
	}
}

func TestLoginWrong(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	u := makeUser(t, s, "secret-123")

	if _, err := s.Login(ctx, u.Username, "wrong-pass", ClientInfo{}); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Fatalf("wrong password: want unauthorized, got %v", err)
	}
	if _, err := s.Login(ctx, dbtest.Name("nobody"), "secret-123", ClientInfo{}); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Fatalf("unknown user: want unauthorized, got %v", err)
	}

	var ve *apperr.ValidationError
	if _, err := s.Login(ctx, " ", "", ClientInfo{}); !errors.As(err, &ve) || len(ve.Fields) != 2 {
		t.Fatalf("empty input: want 2 field errors, got %v", err)
	}
}

func TestLoginInactiveUser(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	u := makeUser(t, s, "secret-123")
	if _, err := s.pool.Exec(ctx, `UPDATE users SET active = false WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, u.Username, "secret-123", ClientInfo{}); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Fatalf("inactive: want unauthorized, got %v", err)
	}
}

func TestLoginRateLimit(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	u := makeUser(t, s, "secret-123")

	for i := 0; i < maxFails; i++ {
		_, _ = s.Login(ctx, u.Username, "wrong-pass", ClientInfo{})
	}
	if _, err := s.Login(ctx, u.Username, "secret-123", ClientInfo{}); !errors.Is(err, apperr.ErrTooManyRequests) {
		t.Fatalf("after %d fails want too many requests, got %v", maxFails, err)
	}

	// A minute later the right password works again.
	later := time.Now().Add(failWindow + time.Second)
	s.now = func() time.Time { return later }
	if _, err := s.Login(ctx, u.Username, "secret-123", ClientInfo{}); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestSessionExpires(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	u := makeUser(t, s, "secret-123")
	sess, err := s.Login(ctx, u.Username, "secret-123", ClientInfo{})
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return sess.ExpiresAt.Add(time.Second) }
	if _, err := s.Me(ctx, sess.Token); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Fatalf("expired session: want unauthorized, got %v", err)
	}
}

func TestCreateAdminRules(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	u := makeUser(t, s, "secret-123")

	if _, err := s.CreateAdmin(ctx, toUpper(u.Username), "", "secret-123"); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("duplicate username: want conflict, got %v", err)
	}
	var ve *apperr.ValidationError
	if _, err := s.CreateAdmin(ctx, "a b", "", "short"); !errors.As(err, &ve) || len(ve.Fields) != 2 {
		t.Fatalf("bad input: want 2 field errors, got %v", err)
	}
}

func TestCheckPassword(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	u := makeUser(t, s, "secret-123")
	if ok, err := s.CheckPassword(ctx, u.ID, "secret-123"); err != nil || !ok {
		t.Fatalf("right password: %v %v", ok, err)
	}
	if ok, _ := s.CheckPassword(ctx, u.ID, "nope-nope"); ok {
		t.Fatal("wrong password accepted")
	}
}

func toUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}
