package reports

import (
	"context"
	"fmt"
	"strings"

	"logsheet/internal/platform/db"
)

type repo struct{}

// groupDef is one way to group a report: the SQL expression and the joins it needs.
type groupDef struct {
	label string
	expr  string
	joins string
}

const (
	joinMachine = " JOIN machines m ON m.id = r.machine_id"
	joinShift   = " JOIN shifts s ON s.id = r.shift_id"
)

var productionGroups = map[string]groupDef{
	"machine":  {"Machine", "m.code", joinMachine},
	"process":  {"Process", "m.process", joinMachine},
	"shift":    {"Shift", "s.code", joinShift},
	"operator": {"Operator", "r.operator", ""},
	"size":     {"Size", "r.size", ""},
	"day":      {"Date", "to_char(r.entry_date, 'YYYY-MM-DD')", ""},
}

var downtimeGroups = map[string]groupDef{
	"reason":  {"Reason", "r.reason", ""},
	"machine": {"Machine", "m.code", joinMachine},
	"shift":   {"Shift", "s.code", joinShift},
	"day":     {"Date", "to_char(r.entry_date, 'YYYY-MM-DD')", ""},
}

var scrapGroups = map[string]groupDef{
	"type":    {"Scrap type", "r.scrap_type", ""},
	"machine": {"Machine", "m.code", joinMachine},
	"shift":   {"Shift", "s.code", joinShift},
	"day":     {"Date", "to_char(r.entry_date, 'YYYY-MM-DD')", ""},
}

// where builds the shared filter. Arguments start at $1.
func where(f Filter) (string, []any) {
	conds := []string{"r.entry_date BETWEEN $1 AND $2"}
	args := []any{f.From, f.To}
	if f.PlantID != nil {
		args = append(args, *f.PlantID)
		conds = append(conds, fmt.Sprintf("r.plant_id = $%d", len(args)))
	}
	if f.MachineID != nil {
		args = append(args, *f.MachineID)
		conds = append(conds, fmt.Sprintf("r.machine_id = $%d", len(args)))
	}
	return strings.Join(conds, " AND "), args
}

// grouped runs "SELECT group, aggregates FROM table GROUP BY group". Rows come back as maps.
func (repo) grouped(ctx context.Context, q db.Querier, table string, g groupDef, aggs []string, keys []string, f Filter, order string) ([]map[string]any, error) {
	w, args := where(f)
	sql := fmt.Sprintf(`SELECT %s AS grp, %s FROM %s r%s WHERE %s GROUP BY 1 ORDER BY %s`,
		g.expr, strings.Join(aggs, ", "), table, g.joins, w, order)
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var grp string
		vals := make([]float64, len(keys))
		ptrs := make([]any, 0, len(keys)+1)
		ptrs = append(ptrs, &grp)
		for i := range vals {
			ptrs = append(ptrs, &vals[i])
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := map[string]any{"group": grp}
		for i, k := range keys {
			m[k] = vals[i]
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// compliance: for every logsheet with a live version, what was expected and what was submitted.
// Expected = machines using the logsheet x days in range x shifts (or 1 for a per-day logsheet).
// tz is the plant time zone name; the delay is from the end of the shift to the submit time.
func (repo) compliance(ctx context.Context, q db.Querier, f Filter, tz string) ([]map[string]any, error) {
	args := []any{f.From, f.To, tz}
	extra := ""
	if f.PlantID != nil {
		args = append(args, *f.PlantID)
		extra += fmt.Sprintf(" AND l.plant_id = $%d", len(args))
	}
	if f.MachineID != nil {
		args = append(args, *f.MachineID)
		extra += fmt.Sprintf(" AND m.id = $%d", len(args))
	}
	sql := `
	WITH days AS (SELECT d::date AS day FROM generate_series($1::date, $2::date, interval '1 day') d),
	exp AS (
	    SELECT l.id AS logsheet_id, l.code, l.name, m.id AS machine_id,
	           (SELECT count(*) FROM days) * CASE WHEN l.frequency = 'day' THEN 1
	               ELSE (SELECT count(*) FROM shifts s WHERE s.plant_id = l.plant_id AND s.active) END AS expected
	      FROM logsheets l
	      JOIN logsheet_machines lm ON lm.logsheet_id = l.id
	      JOIN machines m ON m.id = lm.machine_id AND m.active
	     WHERE l.active AND EXISTS (SELECT 1 FROM logsheet_versions v WHERE v.logsheet_id = l.id AND v.status = 'published')` + extra + `
	),
	fil AS (
	    SELECT e.logsheet_id, count(*) AS filled,
	           avg(extract(epoch FROM (e.submitted_at - ((e.entry_date + s.end_time
	               + CASE WHEN s.end_time <= s.start_time THEN interval '1 day' ELSE interval '0' END) AT TIME ZONE $3))) / 60) AS delay
	      FROM entries e JOIN shifts s ON s.id = e.shift_id
	     WHERE e.status = 'submitted' AND e.entry_date BETWEEN $1 AND $2
	     GROUP BY e.logsheet_id
	)
	SELECT exp.code, exp.name, sum(exp.expected)::float8, coalesce(max(fil.filled), 0)::float8, max(fil.delay)::float8
	  FROM exp LEFT JOIN fil ON fil.logsheet_id = exp.logsheet_id
	 GROUP BY exp.logsheet_id, exp.code, exp.name
	 ORDER BY exp.code`
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var code, name string
		var expected, filled float64
		var delay *float64
		if err := rows.Scan(&code, &name, &expected, &filled, &delay); err != nil {
			return nil, err
		}
		m := map[string]any{"logsheet": code, "name": name, "expected": expected, "filled": filled, "missing": max(expected-filled, 0)}
		if expected > 0 {
			m["rate"] = round1(filled / expected * 100)
		} else {
			m["rate"] = 0.0
		}
		if delay != nil {
			m["avg_delay_min"] = round1(*delay)
		} else {
			m["avg_delay_min"] = nil
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// readingsSummary: per parameter and machine, with how many values were outside min and max.
func (repo) readingsSummary(ctx context.Context, q db.Querier, f Filter) ([]map[string]any, error) {
	w, args := where(f)
	rows, err := q.Query(ctx, `
		SELECT r.parameter, m.code, count(*)::float8, avg(r.value)::float8, min(r.value)::float8, max(r.value)::float8,
		       count(*) FILTER (WHERE (r.min_value IS NOT NULL AND r.value < r.min_value) OR (r.max_value IS NOT NULL AND r.value > r.max_value))::float8
		  FROM rpt_readings r JOIN machines m ON m.id = r.machine_id
		 WHERE `+w+` GROUP BY r.parameter, m.code ORDER BY r.parameter, m.code`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var param, machine string
		var n, avg, lo, hi, bad float64
		if err := rows.Scan(&param, &machine, &n, &avg, &lo, &hi, &bad); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"parameter": param, "machine": machine, "count": n, "avg": round1(avg), "min": lo, "max": hi, "out_of_range": bad})
	}
	return out, rows.Err()
}

// readingsTrend: every value of one parameter, in date order, with its limits.
func (repo) readingsTrend(ctx context.Context, q db.Querier, f Filter) ([]map[string]any, error) {
	w, args := where(f)
	args = append(args, f.Parameter)
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT to_char(r.entry_date, 'YYYY-MM-DD'), s.code, m.code, r.row_label, r.value::float8, r.min_value::float8, r.max_value::float8,
		       (r.min_value IS NOT NULL AND r.value < r.min_value) OR (r.max_value IS NOT NULL AND r.value > r.max_value)
		  FROM rpt_readings r JOIN machines m ON m.id = r.machine_id JOIN shifts s ON s.id = r.shift_id
		 WHERE %s AND r.parameter = $%d ORDER BY r.entry_date, s.code, r.id`, w, len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var day, shift, machine, rowLabel string
		var v float64
		var lo, hi *float64
		var bad bool
		if err := rows.Scan(&day, &shift, &machine, &rowLabel, &v, &lo, &hi, &bad); err != nil {
			return nil, err
		}
		label := day + " S" + shift
		out = append(out, map[string]any{"when": label, "date": day, "shift": shift, "machine": machine, "row": rowLabel, "value": v, "min": lo, "max": hi, "out_of_range": bad})
	}
	return out, rows.Err()
}

func round1(f float64) float64 { return float64(int64(f*10+0.5*sign(f))) / 10 }

func sign(f float64) float64 {
	if f < 0 {
		return -1
	}
	return 1
}
