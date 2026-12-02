package users

import (
	"context"

	"logsheet/internal/platform/db"
)

type repo struct{}

const selectUser = `
	SELECT u.id, u.username, u.full_name, u.role, u.plant_id, p.code, u.employee_id, e.code, e.name,
	       COALESCE((SELECT array_agg(um.machine_id ORDER BY um.machine_id) FROM user_machines um WHERE um.user_id = u.id), '{}'),
	       u.active, u.last_login_at, u.created_at
	  FROM users u
	  LEFT JOIN plants p    ON p.id = u.plant_id
	  LEFT JOIN employees e ON e.id = u.employee_id`

func scanUser(r interface{ Scan(...any) error }) (User, error) {
	var u User
	err := r.Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.PlantID, &u.PlantCode,
		&u.EmployeeID, &u.EmployeeCode, &u.EmployeeName, &u.MachineIDs, &u.Active, &u.LastLoginAt, &u.CreatedAt)
	return u, err
}

func (repo) list(ctx context.Context, q db.Querier, f ListFilter) ([]User, error) {
	rows, err := q.Query(ctx, selectUser+`
		 WHERE ($1 OR u.active)
		   AND ($2 = '' OR u.username ILIKE '%'||$2||'%' OR u.full_name ILIKE '%'||$2||'%' OR e.code ILIKE '%'||$2||'%')
		 ORDER BY u.active DESC, lower(u.username)`, f.IncludeInactive, f.Search)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (repo) byID(ctx context.Context, q db.Querier, id int64) (User, error) {
	return scanUser(q.QueryRow(ctx, selectUser+` WHERE u.id = $1`, id))
}

func (repo) insert(ctx context.Context, q db.Querier, in CreateInput, hash string) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `
		INSERT INTO users (username, full_name, role, plant_id, employee_id, password_hash)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		in.Username, in.FullName, in.Role, in.PlantID, in.EmployeeID, hash).Scan(&id)
	return id, err
}

func (repo) update(ctx context.Context, q db.Querier, id int64, in UpdateInput) error {
	_, err := q.Exec(ctx, `
		UPDATE users SET full_name = $2, role = $3, plant_id = $4, employee_id = $5, active = $6, updated_at = now()
		 WHERE id = $1`, id, in.FullName, in.Role, in.PlantID, in.EmployeeID, in.Active)
	return err
}

func (repo) setPassword(ctx context.Context, q db.Querier, id int64, hash string) error {
	_, err := q.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, id, hash)
	return err
}

func (repo) setMachines(ctx context.Context, q db.Querier, userID int64, machineIDs []int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM user_machines WHERE user_id = $1`, userID); err != nil {
		return err
	}
	if len(machineIDs) == 0 {
		return nil
	}
	_, err := q.Exec(ctx, `
		INSERT INTO user_machines (user_id, machine_id) SELECT $1, unnest($2::bigint[])`, userID, machineIDs)
	return err
}

func (repo) endSessions(ctx context.Context, q db.Querier, userID int64) error {
	_, err := q.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID)
	return err
}

func (repo) usernameTaken(ctx context.Context, q db.Querier, username string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE lower(username) = lower($1))`, username).Scan(&ok)
	return ok, err
}

func (repo) plantActive(ctx context.Context, q db.Querier, id int64) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM plants WHERE id = $1 AND active)`, id).Scan(&ok)
	return ok, err
}

// employee returns the employee's plant and the id of another user linked to it (0 if none).
func (repo) employee(ctx context.Context, q db.Querier, employeeID, exceptUser int64) (plantID int64, active bool, linkedTo int64, err error) {
	err = q.QueryRow(ctx, `
		SELECT e.plant_id, e.active,
		       COALESCE((SELECT u.id FROM users u WHERE u.employee_id = e.id AND u.id <> $2 LIMIT 1), 0)
		  FROM employees e WHERE e.id = $1`, employeeID, exceptUser).Scan(&plantID, &active, &linkedTo)
	return
}

// machinesInPlant returns how many of the ids are active machines of the plant.
func (repo) machinesInPlant(ctx context.Context, q db.Querier, plantID int64, ids []int64) (int, error) {
	var n int
	err := q.QueryRow(ctx, `
		SELECT count(*) FROM machines WHERE plant_id = $1 AND active AND id = ANY($2::bigint[])`, plantID, ids).Scan(&n)
	return n, err
}

// otherActiveAdmins counts active admins other than this user.
func (repo) otherActiveAdmins(ctx context.Context, q db.Querier, userID int64) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM users WHERE role = 'admin' AND active AND id <> $1`, userID).Scan(&n)
	return n, err
}
