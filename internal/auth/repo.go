package auth

import (
	"context"
	"time"

	"logsheet/internal/platform/db"
)

// userRow is what auth needs from the users table.
type userRow struct {
	ID           int64
	Username     string
	FullName     string
	Role         string
	PlantID      *int64
	EmployeeID   *int64
	PasswordHash string
	Active       bool
}

const userCols = `id, username, full_name, role, plant_id, employee_id, password_hash, active`

func scanUser(row interface{ Scan(...any) error }) (userRow, error) {
	var u userRow
	err := row.Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.PlantID, &u.EmployeeID, &u.PasswordHash, &u.Active)
	return u, err
}

type repo struct{}

func (repo) userByUsername(ctx context.Context, q db.Querier, username string) (userRow, error) {
	return scanUser(q.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE lower(username) = lower($1)`, username))
}

func (repo) userByID(ctx context.Context, q db.Querier, id int64) (userRow, error) {
	return scanUser(q.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

func (repo) insertUser(ctx context.Context, q db.Querier, username, fullName, role, hash string) (int64, error) {
	var id int64
	err := q.QueryRow(ctx,
		`INSERT INTO users (username, full_name, role, password_hash) VALUES ($1, $2, $3, $4) RETURNING id`,
		username, fullName, role, hash).Scan(&id)
	return id, err
}

func (repo) insertSession(ctx context.Context, q db.Querier, hash []byte, userID int64, now, expires time.Time, ip, ua string) error {
	_, err := q.Exec(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at, ip, user_agent)
		 VALUES ($1, $2, $3, $3, $4, $5, $6)`,
		hash, userID, now, expires, ip, ua)
	return err
}

// userForSession returns the active user of a session that has not expired.
func (repo) userForSession(ctx context.Context, q db.Querier, hash []byte, now time.Time) (userRow, error) {
	return scanUser(q.QueryRow(ctx,
		`SELECT u.id, u.username, u.full_name, u.role, u.plant_id, u.employee_id, u.password_hash, u.active
		   FROM sessions s JOIN users u ON u.id = s.user_id
		  WHERE s.token_hash = $1 AND s.expires_at > $2 AND u.active`,
		hash, now))
}

func (repo) deleteSession(ctx context.Context, q db.Querier, hash []byte) error {
	_, err := q.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hash)
	return err
}

// deleteExpiredSessions removes old sessions of one user. Sessions are not business data.
func (repo) deleteExpiredSessions(ctx context.Context, q db.Querier, userID int64, now time.Time) error {
	_, err := q.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND expires_at <= $2`, userID, now)
	return err
}

func (repo) touchLogin(ctx context.Context, q db.Querier, userID int64, now time.Time) error {
	_, err := q.Exec(ctx, `UPDATE users SET last_login_at = $2 WHERE id = $1`, userID, now)
	return err
}
