package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/db"
	"logsheet/internal/platform/middleware"
)

// MinPasswordLen is the shortest password we accept.
const MinPasswordLen = 8

// Login limits: at most this many failed logins per username per window.
const (
	maxFails   = 5
	failWindow = time.Minute
)

var (
	errBadLogin = apperr.New(apperr.ErrUnauthorized, "Wrong username or password.")
	errLimited  = apperr.New(apperr.ErrTooManyRequests, "Too many failed logins. Please wait a minute and try again.")
	errNoLogin  = apperr.New(apperr.ErrUnauthorized, "Please log in.")
)

// dummyHash is compared when the user does not exist,
// so a wrong username takes as long as a wrong password.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)

// User is the logged-in user as the API returns it.
type User struct {
	ID         int64  `json:"id"`
	Username   string `json:"username"`
	FullName   string `json:"full_name"`
	Role       string `json:"role"`
	PlantID    *int64 `json:"plant_id"`
	EmployeeID *int64 `json:"employee_id"`
}

func (u userRow) public() User {
	return User{ID: u.ID, Username: u.Username, FullName: u.FullName, Role: u.Role, PlantID: u.PlantID, EmployeeID: u.EmployeeID}
}

// Session is a new login.
type Session struct {
	Token     string // raw token for the cookie. Never log it.
	ExpiresAt time.Time
	User      User
}

// ClientInfo describes where a login came from. Stored on the session.
type ClientInfo struct {
	IP        string
	UserAgent string
}

type Service struct {
	pool    *pgxpool.Pool
	repo    repo
	limiter *limiter
	ttl     time.Duration
	now     func() time.Time
}

func NewService(pool *pgxpool.Pool, ttl time.Duration) *Service {
	return &Service{pool: pool, limiter: newLimiter(maxFails, failWindow), ttl: ttl, now: time.Now}
}

// Login checks the username and password and starts a session.
func (s *Service) Login(ctx context.Context, username, password string, client ClientInfo) (Session, error) {
	username = strings.TrimSpace(username)
	var v apperr.ValidationError
	if username == "" {
		v.Add("username", "Enter your username.")
	}
	if password == "" {
		v.Add("password", "Enter your password.")
	}
	if err := v.OrNil(); err != nil {
		return Session{}, err
	}

	now := s.now()
	if s.limiter.Blocked(username, now) {
		return Session{}, errLimited
	}

	u, err := s.repo.userByUsername(ctx, s.pool, username)
	if err != nil && !db.IsNoRows(err) {
		return Session{}, err
	}
	found := err == nil
	hash := dummyHash
	if found {
		hash = []byte(u.PasswordHash)
	}
	pwOK := bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil
	if !found || !pwOK || !u.Active {
		s.limiter.Fail(username, now)
		return Session{}, errBadLogin
	}
	s.limiter.Reset(username)

	token, tokenHash, err := newToken()
	if err != nil {
		return Session{}, err
	}
	expires := now.Add(s.ttl)
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.repo.deleteExpiredSessions(ctx, tx, u.ID, now); err != nil {
			return err
		}
		if err := s.repo.insertSession(ctx, tx, tokenHash, u.ID, now, expires, trim(client.IP, 64), trim(client.UserAgent, 300)); err != nil {
			return err
		}
		return s.repo.touchLogin(ctx, tx, u.ID, now)
	})
	if err != nil {
		return Session{}, err
	}
	return Session{Token: token, ExpiresAt: expires, User: u.public()}, nil
}

// Logout ends the session. An unknown token is not an error.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.repo.deleteSession(ctx, s.pool, hashToken(token))
}

// Me returns the user of a valid session.
func (s *Service) Me(ctx context.Context, token string) (User, error) {
	if token == "" {
		return User{}, errNoLogin
	}
	u, err := s.repo.userForSession(ctx, s.pool, hashToken(token), s.now())
	if db.IsNoRows(err) {
		return User{}, errNoLogin
	}
	if err != nil {
		return User{}, err
	}
	return u.public(), nil
}

// PrincipalForToken lets the session middleware load the user.
func (s *Service) PrincipalForToken(ctx context.Context, token string) (*middleware.Principal, error) {
	u, err := s.Me(ctx, token)
	if err != nil {
		return nil, err
	}
	return &middleware.Principal{
		UserID: u.ID, Username: u.Username, FullName: u.FullName,
		Role: u.Role, PlantID: u.PlantID, EmployeeID: u.EmployeeID,
	}, nil
}

// CheckPassword reports whether password is right for the user.
// Used when an operator confirms a submit.
func (s *Service) CheckPassword(ctx context.Context, userID int64, password string) (bool, error) {
	u, err := s.repo.userByID(ctx, s.pool, userID)
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return u.Active && bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) == nil, nil
}

// CreateAdmin makes an admin user. It is used by the create-admin command.
func (s *Service) CreateAdmin(ctx context.Context, username, fullName, password string) (User, error) {
	username = strings.TrimSpace(username)
	fullName = strings.TrimSpace(fullName)
	var v apperr.ValidationError
	if err := ValidateUsername(username); err != nil {
		v.Add("username", err.Error())
	}
	if err := ValidatePassword(password); err != nil {
		v.Add("password", err.Error())
	}
	if err := v.OrNil(); err != nil {
		return User{}, err
	}
	if fullName == "" {
		fullName = username
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, err
	}
	id, err := s.repo.insertUser(ctx, s.pool, username, fullName, "admin", hash)
	if db.IsUniqueViolation(err) {
		return User{}, apperr.New(apperr.ErrConflict, "The username "+username+" is already taken.")
	}
	if err != nil {
		return User{}, err
	}
	return User{ID: id, Username: username, FullName: fullName, Role: "admin"}, nil
}

// HashPassword makes a bcrypt hash. The users package uses it too.
func HashPassword(password string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(h), err
}

// ValidatePassword checks the password rules.
func ValidatePassword(p string) error {
	if utf8.RuneCountInString(p) < MinPasswordLen {
		return errors.New("Use at least 8 characters.")
	}
	if len(p) > 72 { // bcrypt only uses the first 72 bytes
		return errors.New("Use at most 72 characters.")
	}
	return nil
}

// ValidateUsername checks the username rules: 3–40 letters, digits, dot, dash or underscore.
func ValidateUsername(u string) error {
	if len(u) < 3 || len(u) > 40 {
		return errors.New("Use 3 to 40 characters.")
	}
	for _, r := range u {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_'
		if !ok {
			return errors.New("Use only letters, digits, dot, dash or underscore.")
		}
	}
	return nil
}

func newToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func trim(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
