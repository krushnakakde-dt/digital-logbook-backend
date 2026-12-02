package defs

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"logsheet/internal/engine"
	"logsheet/internal/platform/db"
)

type repo struct{}

const logsheetSelect = `
	SELECT l.id, l.code, l.name, l.plant_id, p.code, l.process, l.doc_no, l.frequency, l.active,
	       pv.rev, pv.id, dv.rev, dv.id,
	       (SELECT count(*) FROM logsheet_machines lm WHERE lm.logsheet_id = l.id),
	       l.created_at, l.updated_at
	  FROM logsheets l
	  JOIN plants p ON p.id = l.plant_id
	  LEFT JOIN logsheet_versions pv ON pv.logsheet_id = l.id AND pv.status = 'published'
	  LEFT JOIN logsheet_versions dv ON dv.logsheet_id = l.id AND dv.status = 'draft'`

func scanLogsheet(r interface{ Scan(...any) error }) (Logsheet, error) {
	var l Logsheet
	err := r.Scan(&l.ID, &l.Code, &l.Name, &l.PlantID, &l.PlantCode, &l.Process, &l.DocNo, &l.Frequency, &l.Active,
		&l.LiveRev, &l.LiveVersionID, &l.DraftRev, &l.DraftVersionID, &l.MachineCount, &l.CreatedAt, &l.UpdatedAt)
	return l, err
}

func (repo) listLogsheets(ctx context.Context, q db.Querier, f ListFilter) ([]Logsheet, error) {
	rows, err := q.Query(ctx, logsheetSelect+`
		 WHERE ($1::bigint IS NULL OR l.plant_id = $1) AND ($2 OR l.active)
		   AND ($3 = '' OR l.code ILIKE '%'||$3||'%' OR l.name ILIKE '%'||$3||'%' OR l.doc_no ILIKE '%'||$3||'%')
		 ORDER BY p.code, l.code`, f.PlantID, f.IncludeInactive, f.Search)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Logsheet{}
	for rows.Next() {
		l, err := scanLogsheet(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (repo) logsheet(ctx context.Context, q db.Querier, id int64) (Logsheet, error) {
	return scanLogsheet(q.QueryRow(ctx, logsheetSelect+` WHERE l.id = $1`, id))
}

func (repo) insertLogsheet(ctx context.Context, q db.Querier, in LogsheetInput) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `
		INSERT INTO logsheets (code, name, plant_id, process, doc_no, frequency)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		in.Code, in.Name, in.PlantID, in.Process, in.DocNo, in.Frequency).Scan(&id)
	return id, err
}

func (repo) updateLogsheet(ctx context.Context, q db.Querier, id int64, in LogsheetInput, active bool) error {
	_, err := q.Exec(ctx, `
		UPDATE logsheets SET name = $2, process = $3, doc_no = $4, frequency = $5, active = $6, updated_at = now()
		 WHERE id = $1`, id, in.Name, in.Process, in.DocNo, in.Frequency, active)
	return err
}

func (repo) machineIDs(ctx context.Context, q db.Querier, logsheetID int64) ([]int64, error) {
	var ids []int64
	err := q.QueryRow(ctx, `SELECT COALESCE(array_agg(machine_id ORDER BY machine_id), '{}') FROM logsheet_machines WHERE logsheet_id = $1`, logsheetID).Scan(&ids)
	return ids, err
}

func (repo) setMachines(ctx context.Context, q db.Querier, logsheetID int64, ids []int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM logsheet_machines WHERE logsheet_id = $1`, logsheetID); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := q.Exec(ctx, `INSERT INTO logsheet_machines (logsheet_id, machine_id) SELECT $1, unnest($2::bigint[])`, logsheetID, ids)
	return err
}

func (repo) machinesInPlant(ctx context.Context, q db.Querier, plantID int64, ids []int64) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM machines WHERE plant_id = $1 AND active AND id = ANY($2::bigint[])`, plantID, ids).Scan(&n)
	return n, err
}

func (repo) plantActive(ctx context.Context, q db.Querier, id int64) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM plants WHERE id = $1 AND active)`, id).Scan(&ok)
	return ok, err
}

const versionSelect = `
	SELECT v.id, v.logsheet_id, v.rev, v.status, v.based_on_rev, v.created_at, v.published_at,
	       (SELECT count(*) FROM form_defs f WHERE f.version_id = v.id),
	       (SELECT count(*) FROM field_defs d JOIN form_defs f ON f.id = d.form_id WHERE f.version_id = v.id)
	  FROM logsheet_versions v`

func scanVersion(r interface{ Scan(...any) error }) (Version, error) {
	var v Version
	err := r.Scan(&v.ID, &v.LogsheetID, &v.Rev, &v.Status, &v.BasedOnRev, &v.CreatedAt, &v.PublishedAt, &v.FormCount, &v.FieldCount)
	return v, err
}

func (repo) versions(ctx context.Context, q db.Querier, logsheetID int64) ([]Version, error) {
	rows, err := q.Query(ctx, versionSelect+` WHERE v.logsheet_id = $1 ORDER BY v.rev DESC`, logsheetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Version{}
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (repo) version(ctx context.Context, q db.Querier, id int64) (Version, error) {
	return scanVersion(q.QueryRow(ctx, versionSelect+` WHERE v.id = $1`, id))
}

// lockVersion locks the version row for the rest of the transaction and returns its status.
func (repo) lockVersion(ctx context.Context, q db.Querier, id int64) (logsheetID int64, status string, err error) {
	err = q.QueryRow(ctx, `SELECT logsheet_id, status FROM logsheet_versions WHERE id = $1 FOR UPDATE`, id).Scan(&logsheetID, &status)
	return
}

func (repo) insertVersion(ctx context.Context, q db.Querier, logsheetID int64, rev int, basedOn *int, userID int64) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `
		INSERT INTO logsheet_versions (logsheet_id, rev, status, based_on_rev, created_by)
		VALUES ($1, $2, 'draft', $3, $4) RETURNING id`, logsheetID, rev, basedOn, userID).Scan(&id)
	return id, err
}

func (repo) maxRev(ctx context.Context, q db.Querier, logsheetID int64) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT COALESCE(max(rev), 0) FROM logsheet_versions WHERE logsheet_id = $1`, logsheetID).Scan(&n)
	return n, err
}

func (repo) publish(ctx context.Context, q db.Querier, logsheetID, versionID, userID int64) error {
	if _, err := q.Exec(ctx, `UPDATE logsheet_versions SET status = 'retired' WHERE logsheet_id = $1 AND status = 'published'`, logsheetID); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `UPDATE logsheet_versions SET status = 'published', published_at = now(), published_by = $2 WHERE id = $1`, versionID, userID)
	return err
}

// --- forms and fields ---

func (repo) forms(ctx context.Context, q db.Querier, versionID int64) ([]FormDef, error) {
	rows, err := q.Query(ctx, `
		SELECT id, version_id, code, name, layout, sort_order, matrix_rows, min_rows
		  FROM form_defs WHERE version_id = $1 ORDER BY sort_order, id`, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FormDef
	byID := map[int64]int{}
	for rows.Next() {
		var f FormDef
		var mr []byte
		if err := rows.Scan(&f.ID, &f.VersionID, &f.Code, &f.Name, &f.Layout, &f.SortOrder, &mr, &f.MinRows); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(mr, &f.MatrixRows)
		if f.MatrixRows == nil {
			f.MatrixRows = []engine.MatrixRow{}
		}
		f.Fields = []FieldDef{}
		byID[f.ID] = len(out)
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	frows, err := q.Query(ctx, `
		SELECT d.id, d.form_id, d.sort_order, d.key, d.label, d.type, d.part, d.section, d.unit, d.required,
		       d.min_value::float8, d.max_value::float8, d.options, d.master_ref, d.default_value, d.formula,
		       d.auto_fill, d.read_only, d.show_total, d.report_tag
		  FROM field_defs d JOIN form_defs f ON f.id = d.form_id
		 WHERE f.version_id = $1 ORDER BY d.sort_order, d.id`, versionID)
	if err != nil {
		return nil, err
	}
	defer frows.Close()
	for frows.Next() {
		fd, err := scanField(frows)
		if err != nil {
			return nil, err
		}
		if i, ok := byID[fd.FormID]; ok {
			out[i].Fields = append(out[i].Fields, fd)
		}
	}
	if out == nil {
		out = []FormDef{}
	}
	return out, frows.Err()
}

func scanField(r pgx.Row) (FieldDef, error) {
	var fd FieldDef
	var opts []byte
	err := r.Scan(&fd.ID, &fd.FormID, &fd.SortOrder, &fd.Key, &fd.Label, &fd.Type, &fd.Part, &fd.Section, &fd.Unit, &fd.Required,
		&fd.Min, &fd.Max, &opts, &fd.MasterRef, &fd.Default, &fd.Formula, &fd.AutoFill, &fd.ReadOnly, &fd.ShowTotal, &fd.ReportTag)
	if err != nil {
		return fd, err
	}
	_ = json.Unmarshal(opts, &fd.Options)
	if fd.Options == nil {
		fd.Options = []string{}
	}
	return fd, nil
}

// formVersion returns the version of a form.
func (repo) formVersion(ctx context.Context, q db.Querier, formID int64) (int64, error) {
	var v int64
	err := q.QueryRow(ctx, `SELECT version_id FROM form_defs WHERE id = $1`, formID).Scan(&v)
	return v, err
}

// fieldForm returns the form and version of a field.
func (repo) fieldForm(ctx context.Context, q db.Querier, fieldID int64) (formID, versionID int64, err error) {
	err = q.QueryRow(ctx, `SELECT f.id, f.version_id FROM field_defs d JOIN form_defs f ON f.id = d.form_id WHERE d.id = $1`, fieldID).Scan(&formID, &versionID)
	return
}

func (repo) formLayout(ctx context.Context, q db.Querier, formID int64) (string, error) {
	var l string
	err := q.QueryRow(ctx, `SELECT layout FROM form_defs WHERE id = $1`, formID).Scan(&l)
	return l, err
}

func (repo) formCodes(ctx context.Context, q db.Querier, versionID int64) ([]string, error) {
	var codes []string
	err := q.QueryRow(ctx, `SELECT COALESCE(array_agg(code), '{}') FROM form_defs WHERE version_id = $1`, versionID).Scan(&codes)
	return codes, err
}

func jsonb(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (repo) insertForm(ctx context.Context, q db.Querier, versionID int64, in FormInput) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `
		INSERT INTO form_defs (version_id, code, name, layout, matrix_rows, min_rows, sort_order)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, (SELECT COALESCE(max(sort_order), 0) + 1 FROM form_defs WHERE version_id = $1))
		RETURNING id`, versionID, in.Code, in.Name, in.Layout, jsonb(in.MatrixRows), in.MinRows).Scan(&id)
	return id, err
}

func (repo) updateForm(ctx context.Context, q db.Querier, id int64, in FormInput) error {
	_, err := q.Exec(ctx, `
		UPDATE form_defs SET code = $2, name = $3, layout = $4, matrix_rows = $5::jsonb, min_rows = $6, updated_at = now()
		 WHERE id = $1`, id, in.Code, in.Name, in.Layout, jsonb(in.MatrixRows), in.MinRows)
	return err
}

func (repo) deleteForm(ctx context.Context, q db.Querier, id int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM field_defs WHERE form_id = $1`, id); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `DELETE FROM form_defs WHERE id = $1`, id)
	return err
}

func (repo) reorderForms(ctx context.Context, q db.Querier, versionID int64, ids []int64) (int64, error) {
	tag, err := q.Exec(ctx, `
		UPDATE form_defs f SET sort_order = o.ord, updated_at = now()
		  FROM unnest($2::bigint[]) WITH ORDINALITY AS o(id, ord)
		 WHERE f.id = o.id AND f.version_id = $1`, versionID, ids)
	return tag.RowsAffected(), err
}

func (repo) countForms(ctx context.Context, q db.Querier, versionID int64) (int64, error) {
	var n int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM form_defs WHERE version_id = $1`, versionID).Scan(&n)
	return n, err
}

const fieldCols = `key, label, type, part, section, unit, required, min_value, max_value, options, master_ref, default_value, formula, auto_fill, read_only, show_total, report_tag`

func fieldArgs(in FieldInput) []any {
	return []any{in.Key, in.Label, in.Type, in.Part, in.Section, in.Unit, in.Required, in.Min, in.Max, jsonb(in.Options),
		in.MasterRef, in.Default, in.Formula, in.AutoFill, in.ReadOnly, in.ShowTotal, in.ReportTag}
}

func (repo) insertField(ctx context.Context, q db.Querier, formID int64, in FieldInput) (int64, error) {
	var id int64
	args := append([]any{formID}, fieldArgs(in)...)
	err := q.QueryRow(ctx, `
		INSERT INTO field_defs (form_id, `+fieldCols+`, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::jsonb, $12, $13, $14, $15, $16, $17, $18,
		        (SELECT COALESCE(max(sort_order), 0) + 1 FROM field_defs WHERE form_id = $1))
		RETURNING id`, args...).Scan(&id)
	return id, err
}

func (repo) updateField(ctx context.Context, q db.Querier, id int64, in FieldInput) error {
	args := append([]any{id}, fieldArgs(in)...)
	_, err := q.Exec(ctx, `
		UPDATE field_defs SET key = $2, label = $3, type = $4, part = $5, section = $6, unit = $7, required = $8,
		       min_value = $9, max_value = $10, options = $11::jsonb, master_ref = $12, default_value = $13,
		       formula = $14, auto_fill = $15, read_only = $16, show_total = $17, report_tag = $18, updated_at = now()
		 WHERE id = $1`, args...)
	return err
}

func (repo) deleteField(ctx context.Context, q db.Querier, id int64) error {
	_, err := q.Exec(ctx, `DELETE FROM field_defs WHERE id = $1`, id)
	return err
}

func (repo) reorderFields(ctx context.Context, q db.Querier, formID int64, ids []int64) (int64, error) {
	tag, err := q.Exec(ctx, `
		UPDATE field_defs d SET sort_order = o.ord, updated_at = now()
		  FROM unnest($2::bigint[]) WITH ORDINALITY AS o(id, ord)
		 WHERE d.id = o.id AND d.form_id = $1`, formID, ids)
	return tag.RowsAffected(), err
}

func (repo) countFields(ctx context.Context, q db.Querier, formID int64) (int64, error) {
	var n int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM field_defs WHERE form_id = $1`, formID).Scan(&n)
	return n, err
}

func (repo) field(ctx context.Context, q db.Querier, id int64) (FieldDef, error) {
	return scanField(q.QueryRow(ctx, `
		SELECT id, form_id, sort_order, key, label, type, part, section, unit, required,
		       min_value::float8, max_value::float8, options, master_ref, default_value, formula,
		       auto_fill, read_only, show_total, report_tag
		  FROM field_defs WHERE id = $1`, id))
}

// copyVersion copies every form and field of one version into another.
func (repo) copyVersion(ctx context.Context, q db.Querier, fromID, toID int64) error {
	_, err := q.Exec(ctx, `
		WITH src AS (
		    SELECT id, code, name, layout, sort_order, matrix_rows, min_rows FROM form_defs WHERE version_id = $1
		), ins AS (
		    INSERT INTO form_defs (version_id, code, name, layout, sort_order, matrix_rows, min_rows)
		    SELECT $2, code, name, layout, sort_order, matrix_rows, min_rows FROM src
		    RETURNING id, code
		)
		INSERT INTO field_defs (form_id, `+fieldCols+`, sort_order)
		SELECT ins.id, d.key, d.label, d.type, d.part, d.section, d.unit, d.required, d.min_value, d.max_value,
		       d.options, d.master_ref, d.default_value, d.formula, d.auto_fill, d.read_only, d.show_total,
		       d.report_tag, d.sort_order
		  FROM field_defs d JOIN src ON src.id = d.form_id JOIN ins ON ins.code = src.code`, fromID, toID)
	return err
}

func (repo) log(ctx context.Context, q db.Querier, logsheetID int64, versionID *int64, action string, detail any, userID int64) error {
	_, err := q.Exec(ctx, `INSERT INTO def_log (logsheet_id, version_id, action, detail, user_id) VALUES ($1, $2, $3, $4::jsonb, $5)`,
		logsheetID, versionID, action, jsonb(detail), userID)
	return err
}
