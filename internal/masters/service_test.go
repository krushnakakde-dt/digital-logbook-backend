package masters

import (
	"context"
	"errors"
	"testing"

	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/dbtest"
	"logsheet/internal/platform/middleware"
)

func fieldErr(t *testing.T, err error, field string) {
	t.Helper()
	var ve *apperr.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want validation error on %q, got %v", field, err)
	}
	for _, f := range ve.Fields {
		if f.Field == field {
			return
		}
	}
	t.Fatalf("want field error on %q, got %v", field, ve.Fields)
}

func TestOperatorScope(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	s := NewService(pool)
	plant := dbtest.Plant(t, pool)
	other := dbtest.Plant(t, pool)
	m1 := dbtest.Machine(t, pool, plant, "M1")
	m2 := dbtest.Machine(t, pool, plant, "M2")
	dbtest.Machine(t, pool, other, "X1")

	uid := dbtest.User(t, pool, "operator", &plant)
	op := &middleware.Principal{UserID: uid, Role: "operator", PlantID: &plant}

	// No allowed machines set: all machines of the plant.
	got, err := s.Machines(ctx, op, Filter{})
	if err != nil || len(got) != 2 {
		t.Fatalf("want 2 machines, got %v %v", len(got), err)
	}

	// With one allowed machine: only that one.
	if _, err := pool.Exec(ctx, `INSERT INTO user_machines (user_id, machine_id) VALUES ($1, $2)`, uid, m2); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Machines(ctx, op, Filter{})
	if len(got) != 1 || got[0].ID != m2 {
		t.Fatalf("want only machine %d, got %+v", m2, got)
	}
	_ = m1

	// Asking for another plant is refused.
	if _, err := s.Machines(ctx, op, Filter{PlantID: &other}); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("other plant: want forbidden, got %v", err)
	}
	// An operator without a plant sees nothing.
	if _, err := s.Shifts(ctx, &middleware.Principal{UserID: 1, Role: "operator"}, Filter{}); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("no plant: want forbidden, got %v", err)
	}
	// The admin sees machines of any plant.
	admin := &middleware.Principal{UserID: 1, Role: "admin"}
	got, _ = s.Machines(ctx, admin, Filter{PlantID: &other})
	if len(got) != 1 {
		t.Fatalf("admin: want 1 machine in other plant, got %d", len(got))
	}
}

func TestItemsPerPlant(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	s := NewService(pool)
	plant := dbtest.Plant(t, pool)
	other := dbtest.Plant(t, pool)
	code := dbtest.Name("list")
	var listID int64
	if err := pool.QueryRow(ctx, `INSERT INTO master_lists (code, name) VALUES ($1, $1) RETURNING id`, code).Scan(&listID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO master_items (list_id, plant_id, code, label, sort_order, active) VALUES
		($1, NULL, 'ALL', 'For all', 1, true),
		($1, $2, 'MINE', 'Mine', 2, true),
		($1, $3, 'THEIRS', 'Theirs', 3, true),
		($1, NULL, 'OLD', 'Old', 4, false)`, listID, plant, other); err != nil {
		t.Fatal(err)
	}
	admin := &middleware.Principal{UserID: 1, Role: "admin"}
	got, err := s.Items(ctx, admin, code, Filter{PlantID: &plant})
	if err != nil || len(got) != 2 || got[0].Code != "ALL" || got[1].Code != "MINE" {
		t.Fatalf("want ALL + MINE, got %+v %v", got, err)
	}
	if _, err := s.Items(ctx, admin, "no_such_list", Filter{}); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("unknown list: want not found, got %v", err)
	}
}
