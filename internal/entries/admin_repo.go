package entries

import (
	"context"
	"encoding/json"

	"logsheet/internal/platform/db"
)

const searchWhere = `
	 WHERE ($1::bigint IS NULL OR m.plant_id = $1)
	   AND ($2::bigint IS NULL OR e.logsheet_id = $2)
	   AND ($3::bigint IS NULL OR e.machine_id = $3)
	   AND ($4::bigint IS NULL OR e.shift_id = $4)
	   AND ($5::bigint IS NULL OR e.created_by = $5 OR e.submitted_by = $5)
	   AND ($6 = '' OR ($6 = 'reopened' AND e.status = 'draft' AND e.reopen_reason <> '')
	                OR ($6 = 'draft' AND e.status = 'draft' AND e.reopen_reason = '')
	                OR ($6 NOT IN ('reopened', 'draft') AND e.status = $6))
	   AND ($7 = '' OR e.entry_date >= $7::date)
	   AND ($8 = '' OR e.entry_date <= $8::date)`

func searchArgs(f SearchFilter) []any {
	return []any{f.PlantID, f.LogsheetID, f.MachineID, f.ShiftID, f.OperatorID, f.Status, f.DateFrom, f.DateTo}
}

const searchFrom = `
	  FROM entries e
	  JOIN logsheets l         ON l.id = e.logsheet_id
	  JOIN logsheet_versions v ON v.id = e.version_id
	  JOIN machines m          ON m.id = e.machine_id
	  JOIN plants p            ON p.id = m.plant_id
	  JOIN shifts s            ON s.id = e.shift_id
	  JOIN users cu            ON cu.id = e.created_by
	  LEFT JOIN users su       ON su.id = e.submitted_by`

func (repo) search(ctx context.Context, q db.Querier, f SearchFilter) (SearchResult, error) {
	var out SearchResult
	if err := q.QueryRow(ctx, `SELECT count(*)`+searchFrom+searchWhere, searchArgs(f)...).Scan(&out.Total); err != nil {
		return out, err
	}
	args := append(searchArgs(f), f.Limit, f.Offset)
	rows, err := q.Query(ctx, `
		SELECT e.id, e.logsheet_id, l.code, l.name, v.rev, p.code, m.code, s.code, to_char(e.entry_date, 'YYYY-MM-DD'),
		       CASE WHEN e.status = 'draft' AND e.reopen_reason <> '' THEN 'reopened' ELSE e.status END,
		       cu.full_name, su.full_name, e.submitted_at, e.updated_at`+searchFrom+searchWhere+`
		 ORDER BY e.entry_date DESC, s.sort_order DESC, l.code, m.code
		 LIMIT $9 OFFSET $10`, args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Rows = []SearchRow{}
	for rows.Next() {
		var r SearchRow
		if err := rows.Scan(&r.ID, &r.LogsheetID, &r.LogsheetCode, &r.LogsheetName, &r.Rev, &r.PlantCode, &r.MachineCode, &r.ShiftCode,
			&r.EntryDate, &r.Status, &r.CreatedByName, &r.SubmittedName, &r.SubmittedAt, &r.UpdatedAt); err != nil {
			return out, err
		}
		out.Rows = append(out.Rows, r)
	}
	return out, rows.Err()
}

func (repo) logItems(ctx context.Context, q db.Querier, entryID int64) ([]LogItem, error) {
	rows, err := q.Query(ctx, `
		SELECT g.id, g.action, u.full_name, g.at, g.reason, g.changes
		  FROM entry_log g JOIN users u ON u.id = g.user_id
		 WHERE g.entry_id = $1 ORDER BY g.at DESC, g.id DESC`, entryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LogItem{}
	for rows.Next() {
		var it LogItem
		var ch []byte
		if err := rows.Scan(&it.ID, &it.Action, &it.UserName, &it.At, &it.Reason, &ch); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(ch, &it.Changes)
		if it.Changes == nil {
			it.Changes = []change{}
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (repo) reopen(ctx context.Context, q db.Querier, id int64, reason string, userID int64) error {
	_, err := q.Exec(ctx, `
		UPDATE entries SET status = 'draft', reopen_reason = $2, lock_version = lock_version + 1,
		       updated_by = $3, updated_at = now()
		 WHERE id = $1`, id, reason, userID)
	return err
}

func (repo) void(ctx context.Context, q db.Querier, id int64, reason string, userID int64) error {
	_, err := q.Exec(ctx, `
		UPDATE entries SET status = 'void', void_reason = $2, lock_version = lock_version + 1,
		       updated_by = $3, updated_at = now()
		 WHERE id = $1`, id, reason, userID)
	return err
}
