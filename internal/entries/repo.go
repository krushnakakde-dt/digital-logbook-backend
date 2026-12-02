package entries

import (
	"context"
	"encoding/json"
	"time"

	"logsheet/internal/platform/db"
)

type repo struct{}

// machineAllowed: the user's plant owns the machine, and the user has no machine list or the machine is in it.
func (repo) machineAllowed(ctx context.Context, q db.Querier, userID, machineID int64) (plantID int64, ok bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT m.plant_id,
		       u.plant_id = m.plant_id AND m.active AND (
		           NOT EXISTS (SELECT 1 FROM user_machines um WHERE um.user_id = u.id)
		           OR EXISTS (SELECT 1 FROM user_machines um WHERE um.user_id = u.id AND um.machine_id = m.id))
		  FROM machines m, users u
		 WHERE m.id = $2 AND u.id = $1`, userID, machineID).Scan(&plantID, &ok)
	return
}

type shiftRow struct {
	ID      int64
	PlantID int64
	Code    string
	Name    string
	Start   string
	End     string
	Active  bool
}

func (repo) shift(ctx context.Context, q db.Querier, id int64) (shiftRow, error) {
	var s shiftRow
	err := q.QueryRow(ctx, `
		SELECT id, plant_id, code, name, to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI'), active
		  FROM shifts WHERE id = $1`, id).Scan(&s.ID, &s.PlantID, &s.Code, &s.Name, &s.Start, &s.End, &s.Active)
	return s, err
}

// logsheetForMachine returns the published version of a logsheet that the machine uses.
func (repo) liveVersion(ctx context.Context, q db.Querier, logsheetID, machineID int64) (versionID int64, err error) {
	err = q.QueryRow(ctx, `
		SELECT v.id FROM logsheets l
		  JOIN logsheet_machines lm ON lm.logsheet_id = l.id AND lm.machine_id = $2
		  JOIN logsheet_versions v ON v.logsheet_id = l.id AND v.status = 'published'
		 WHERE l.id = $1 AND l.active`, logsheetID, machineID).Scan(&versionID)
	return
}

func (repo) today(ctx context.Context, q db.Querier, machineID, shiftID int64, date string) ([]TodayItem, error) {
	rows, err := q.Query(ctx, `
		SELECT l.id, l.code, l.name, v.rev, e.id, e.status, COALESCE(e.reopen_reason, ''), e.updated_at
		  FROM logsheets l
		  JOIN logsheet_machines lm ON lm.logsheet_id = l.id AND lm.machine_id = $1
		  JOIN logsheet_versions v  ON v.logsheet_id = l.id AND v.status = 'published'
		  LEFT JOIN entries e ON e.logsheet_id = l.id AND e.machine_id = $1 AND e.shift_id = $2
		                     AND e.entry_date = $3::date AND e.status <> 'void'
		 WHERE l.active
		 ORDER BY l.code`, machineID, shiftID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TodayItem{}
	for rows.Next() {
		var it TodayItem
		var status *string
		if err := rows.Scan(&it.LogsheetID, &it.Code, &it.Name, &it.Rev, &it.EntryID, &status, &it.ReopenReason, &it.UpdatedAt); err != nil {
			return nil, err
		}
		switch {
		case status == nil:
			it.Status = "todo"
		case *status == "draft" && it.ReopenReason != "":
			it.Status = "reopened"
		default:
			it.Status = *status
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (repo) liveEntryID(ctx context.Context, q db.Querier, in OpenInput) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `
		SELECT id FROM entries
		 WHERE logsheet_id = $1 AND machine_id = $2 AND shift_id = $3 AND entry_date = $4::date AND status <> 'void'`,
		in.LogsheetID, in.MachineID, in.ShiftID, in.Date).Scan(&id)
	return id, err
}

func (repo) insertEntry(ctx context.Context, q db.Querier, in OpenInput, versionID int64, data any, userID int64) (int64, error) {
	b, _ := json.Marshal(data)
	var id int64
	err := q.QueryRow(ctx, `
		INSERT INTO entries (logsheet_id, version_id, machine_id, shift_id, entry_date, data, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5::date, $6::jsonb, $7, $7) RETURNING id`,
		in.LogsheetID, versionID, in.MachineID, in.ShiftID, in.Date, string(b), userID).Scan(&id)
	return id, err
}

const entrySelect = `
	SELECT e.id, e.logsheet_id, l.code, l.name, e.version_id, v.rev, m.plant_id, e.machine_id, m.code, m.name,
	       e.shift_id, s.code, s.name, to_char(e.entry_date, 'YYYY-MM-DD'), e.status, e.data, e.lock_version,
	       e.created_by, cu.full_name, e.created_at, e.updated_at, e.submitted_by, su.full_name, e.submitted_at, e.reopen_reason, e.void_reason
	  FROM entries e
	  JOIN logsheets l          ON l.id = e.logsheet_id
	  JOIN logsheet_versions v  ON v.id = e.version_id
	  JOIN machines m           ON m.id = e.machine_id
	  JOIN shifts s             ON s.id = e.shift_id
	  JOIN users cu             ON cu.id = e.created_by
	  LEFT JOIN users su        ON su.id = e.submitted_by`

func (repo) entry(ctx context.Context, q db.Querier, id int64, forUpdate bool) (Entry, error) {
	sql := entrySelect + ` WHERE e.id = $1`
	if forUpdate {
		sql += ` FOR UPDATE OF e`
	}
	var e Entry
	var data []byte
	err := q.QueryRow(ctx, sql, id).Scan(&e.ID, &e.LogsheetID, &e.LogsheetCode, &e.LogsheetName, &e.VersionID, &e.Rev,
		&e.PlantID, &e.MachineID, &e.MachineCode, &e.MachineName, &e.ShiftID, &e.ShiftCode, &e.ShiftName, &e.EntryDate,
		&e.Status, &data, &e.LockVersion, &e.CreatedBy, &e.CreatedByName, &e.CreatedAt, &e.UpdatedAt,
		&e.SubmittedBy, &e.SubmittedName, &e.SubmittedAt, &e.ReopenReason, &e.VoidReason)
	if err == nil {
		_ = json.Unmarshal(data, &e.Data)
	}
	return e, err
}

func (repo) saveData(ctx context.Context, q db.Querier, id int64, data any, userID int64) (int, time.Time, error) {
	b, _ := json.Marshal(data)
	var lv int
	var at time.Time
	err := q.QueryRow(ctx, `
		UPDATE entries SET data = $2::jsonb, lock_version = lock_version + 1, updated_by = $3, updated_at = now()
		 WHERE id = $1 RETURNING lock_version, updated_at`, id, string(b), userID).Scan(&lv, &at)
	return lv, at, err
}

func (repo) markSubmitted(ctx context.Context, q db.Querier, id, userID int64) error {
	_, err := q.Exec(ctx, `
		UPDATE entries SET status = 'submitted', submitted_by = $2, submitted_at = now(), reopen_reason = ''
		 WHERE id = $1`, id, userID)
	return err
}

func (repo) log(ctx context.Context, q db.Querier, entryID int64, action string, userID int64, changes any, reason string) error {
	b, _ := json.Marshal(changes)
	_, err := q.Exec(ctx, `INSERT INTO entry_log (entry_id, action, user_id, changes, reason) VALUES ($1, $2, $3, $4::jsonb, $5)`,
		entryID, action, userID, string(b), reason)
	return err
}

// displayName is the name shown on the logsheet: the linked employee's name, else the user's full name.
func (repo) displayName(ctx context.Context, q db.Querier, userID int64) (string, error) {
	var n string
	err := q.QueryRow(ctx, `
		SELECT COALESCE(e.name, u.full_name) FROM users u LEFT JOIN employees e ON e.id = u.employee_id WHERE u.id = $1`,
		userID).Scan(&n)
	return n, err
}

func (repo) history(ctx context.Context, q db.Querier, userID int64, since string) ([]HistoryItem, error) {
	rows, err := q.Query(ctx, `
		SELECT e.id, l.code, l.name, v.rev, m.code, s.code, to_char(e.entry_date, 'YYYY-MM-DD'), e.status, e.updated_at, e.submitted_at
		  FROM entries e
		  JOIN logsheets l ON l.id = e.logsheet_id
		  JOIN logsheet_versions v ON v.id = e.version_id
		  JOIN machines m ON m.id = e.machine_id
		  JOIN shifts s ON s.id = e.shift_id
		 WHERE (e.created_by = $1 OR e.submitted_by = $1) AND e.entry_date >= $2::date AND e.status <> 'void'
		 ORDER BY e.entry_date DESC, s.sort_order DESC, l.code`, userID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryItem{}
	for rows.Next() {
		var h HistoryItem
		if err := rows.Scan(&h.ID, &h.LogsheetCode, &h.LogsheetName, &h.Rev, &h.MachineCode, &h.ShiftCode, &h.EntryDate, &h.Status, &h.UpdatedAt, &h.SubmittedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
