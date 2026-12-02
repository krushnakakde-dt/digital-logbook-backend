package masters

import (
	"context"

	"github.com/jackc/pgx/v5"

	"logsheet/internal/platform/db"
)

type repo struct{}

func collect[T any](rows pgx.Rows, err error, scan func(pgx.Rows, *T) error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (repo) plants(ctx context.Context, q db.Querier, f Filter) ([]Plant, error) {
	rows, err := q.Query(ctx, `
		SELECT id, code, name, active FROM plants
		 WHERE ($1::bigint IS NULL OR id = $1) AND ($2 OR active)
		 ORDER BY code`, f.PlantID, f.IncludeInactive)
	return collect(rows, err, func(r pgx.Rows, p *Plant) error {
		return r.Scan(&p.ID, &p.Code, &p.Name, &p.Active)
	})
}

func (repo) plantExists(ctx context.Context, q db.Querier, id int64) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM plants WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}

// machines returns machines. If onlyUser is set, it keeps the machines that user may fill.
func (repo) machines(ctx context.Context, q db.Querier, f Filter, onlyUser *int64) ([]Machine, error) {
	rows, err := q.Query(ctx, `
		SELECT m.id, m.plant_id, m.code, m.name, m.process, m.make, m.active
		  FROM machines m
		 WHERE ($1::bigint IS NULL OR m.plant_id = $1) AND ($2 OR m.active)
		   AND ($3::bigint IS NULL
		        OR NOT EXISTS (SELECT 1 FROM user_machines um WHERE um.user_id = $3)
		        OR EXISTS (SELECT 1 FROM user_machines um WHERE um.user_id = $3 AND um.machine_id = m.id))
		 ORDER BY m.process, m.code`, f.PlantID, f.IncludeInactive, onlyUser)
	return collect(rows, err, func(r pgx.Rows, m *Machine) error {
		return r.Scan(&m.ID, &m.PlantID, &m.Code, &m.Name, &m.Process, &m.Make, &m.Active)
	})
}

const shiftCols = `id, plant_id, code, name, to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI'), sort_order, active`

func scanShift(r interface{ Scan(...any) error }, s *Shift) error {
	return r.Scan(&s.ID, &s.PlantID, &s.Code, &s.Name, &s.StartTime, &s.EndTime, &s.SortOrder, &s.Active)
}

func (repo) shifts(ctx context.Context, q db.Querier, f Filter) ([]Shift, error) {
	rows, err := q.Query(ctx, `
		SELECT `+shiftCols+` FROM shifts
		 WHERE ($1::bigint IS NULL OR plant_id = $1) AND ($2 OR active)
		 ORDER BY plant_id, sort_order, code`, f.PlantID, f.IncludeInactive)
	return collect(rows, err, func(r pgx.Rows, s *Shift) error { return scanShift(r, s) })
}

func (repo) employees(ctx context.Context, q db.Querier, f Filter) ([]Employee, error) {
	rows, err := q.Query(ctx, `
		SELECT id, plant_id, code, name, designation, active FROM employees
		 WHERE ($1::bigint IS NULL OR plant_id = $1) AND ($2 OR active)
		 ORDER BY code`, f.PlantID, f.IncludeInactive)
	return collect(rows, err, func(r pgx.Rows, e *Employee) error {
		return r.Scan(&e.ID, &e.PlantID, &e.Code, &e.Name, &e.Designation, &e.Active)
	})
}

func (repo) lists(ctx context.Context, q db.Querier) ([]List, error) {
	rows, err := q.Query(ctx, `
		SELECT l.id, l.code, l.name, l.description, l.active,
		       (SELECT count(*) FROM master_items i WHERE i.list_id = l.id AND i.active)
		  FROM master_lists l
		 WHERE l.active
		 ORDER BY l.name`)
	return collect(rows, err, func(r pgx.Rows, l *List) error {
		return r.Scan(&l.ID, &l.Code, &l.Name, &l.Description, &l.Active, &l.ItemCount)
	})
}

func (repo) listExists(ctx context.Context, q db.Querier, code string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM master_lists WHERE code = $1 AND active)`, code).Scan(&ok)
	return ok, err
}

// items returns a list's values for one plant: the plant's own values plus the all-plant ones.
func (repo) items(ctx context.Context, q db.Querier, listCode string, f Filter) ([]Item, error) {
	rows, err := q.Query(ctx, `
		SELECT i.id, i.plant_id, i.code, i.label, i.sort_order, i.active
		  FROM master_items i JOIN master_lists l ON l.id = i.list_id
		 WHERE l.code = $1
		   AND ($2::bigint IS NULL OR i.plant_id IS NULL OR i.plant_id = $2)
		   AND ($3 OR i.active)
		 ORDER BY i.sort_order, i.label`, listCode, f.PlantID, f.IncludeInactive)
	return collect(rows, err, func(r pgx.Rows, i *Item) error {
		return r.Scan(&i.ID, &i.PlantID, &i.Code, &i.Label, &i.SortOrder, &i.Active)
	})
}
