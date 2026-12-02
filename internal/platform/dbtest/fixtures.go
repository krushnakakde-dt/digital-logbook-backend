package dbtest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Plant makes a plant with a random code and returns its id.
func Plant(t testing.TB, pool *pgxpool.Pool) int64 {
	t.Helper()
	var id int64
	code := Name("P")
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO plants (code, name) VALUES ($1, $1) RETURNING id`, code).Scan(&id); err != nil {
		t.Fatalf("make plant: %v", err)
	}
	return id
}

// Machine makes a machine in a plant and returns its id.
func Machine(t testing.TB, pool *pgxpool.Pool, plantID int64, code string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO machines (plant_id, code, name, process) VALUES ($1, $2, $2, 'TST') RETURNING id`,
		plantID, code).Scan(&id); err != nil {
		t.Fatalf("make machine: %v", err)
	}
	return id
}

// Employee makes an employee in a plant and returns its id.
func Employee(t testing.TB, pool *pgxpool.Pool, plantID int64, code string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO employees (plant_id, code, name, designation) VALUES ($1, $2, 'Test Person '||$2, 'Operator') RETURNING id`,
		plantID, code).Scan(&id); err != nil {
		t.Fatalf("make employee: %v", err)
	}
	return id
}

// User makes a user row directly (password hash is not usable for login) and returns its id.
func User(t testing.TB, pool *pgxpool.Pool, role string, plantID *int64) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO users (username, full_name, role, plant_id, password_hash) VALUES ($1, 'Test User', $2, $3, 'x') RETURNING id`,
		Name("u"), role, plantID).Scan(&id); err != nil {
		t.Fatalf("make user: %v", err)
	}
	return id
}
