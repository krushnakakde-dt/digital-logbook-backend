package masters

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Option is one choice of a lookup field: the stored code and the label shown.
type Option struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// Options returns the choices for each master_ref, for one plant.
// Refs: machines | shifts | employees | list:<code>. Unknown refs are left out.
func (s *Service) Options(ctx context.Context, plantID int64, refs []string) (map[string][]Option, error) {
	out := map[string][]Option{}
	for _, ref := range refs {
		if _, done := out[ref]; done {
			continue
		}
		var q string
		args := []any{plantID}
		switch {
		case ref == "machines":
			q = `SELECT code, code || ' – ' || name FROM machines WHERE plant_id = $1 AND active ORDER BY process, code`
		case ref == "shifts":
			q = `SELECT code, name FROM shifts WHERE plant_id = $1 AND active ORDER BY sort_order, code`
		case ref == "employees":
			q = `SELECT code, code || ' – ' || name FROM employees WHERE plant_id = $1 AND active ORDER BY code`
		case strings.HasPrefix(ref, "list:"):
			q = `SELECT i.code, i.label FROM master_items i JOIN master_lists l ON l.id = i.list_id
			      WHERE l.code = $2 AND l.active AND i.active AND (i.plant_id IS NULL OR i.plant_id = $1)
			      ORDER BY i.sort_order, i.label`
			args = append(args, strings.TrimPrefix(ref, "list:"))
		default:
			continue
		}
		rows, err := s.pool.Query(ctx, q, args...)
		opts, err := collect(rows, err, func(r pgx.Rows, o *Option) error { return r.Scan(&o.Code, &o.Label) })
		if err != nil {
			return nil, err
		}
		out[ref] = opts
	}
	return out, nil
}

// ListExists reports whether an active master list has this code.
func (s *Service) ListExists(ctx context.Context, code string) (bool, error) {
	return s.repo.listExists(ctx, s.pool, code)
}
