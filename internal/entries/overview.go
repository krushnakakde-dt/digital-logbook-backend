package entries

import (
	"context"
	"fmt"
	"time"

	"logsheet/internal/platform/apperr"
)

// Overview is the admin home: machine × shift grid for one plant and date, plus setup warnings.
type Overview struct {
	Date     string          `json:"date"`
	PlantID  int64           `json:"plant_id"`
	Shifts   []OverviewShift `json:"shifts"`
	Rows     []OverviewRow   `json:"rows"`
	Counts   map[string]int  `json:"counts"` // todo, draft, reopened, submitted, missing
	Warnings []Warning       `json:"warnings"`
}

type OverviewShift struct {
	ID        int64  `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Ended     bool   `json:"ended"` // the shift is over (plant time zone)
}

type OverviewRow struct {
	MachineID int64          `json:"machine_id"`
	Code      string         `json:"code"`
	Name      string         `json:"name"`
	Process   string         `json:"process"`
	Cells     []OverviewCell `json:"cells"` // one per shift, same order as Shifts
}

type OverviewCell struct {
	ShiftID int64          `json:"shift_id"`
	Items   []OverviewItem `json:"items"`
}

// OverviewItem is one logsheet expected on a machine in a shift.
type OverviewItem struct {
	LogsheetID int64  `json:"logsheet_id"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	EntryID    *int64 `json:"entry_id"`
	Status     string `json:"status"` // todo | draft | reopened | submitted | missing
}

// Warning is a setup problem the admin should fix.
type Warning struct {
	Kind       string `json:"kind"` // machine_without_logsheet | logsheet_not_published | logsheet_without_machine
	Message    string `json:"message"`
	LogsheetID *int64 `json:"logsheet_id,omitempty"`
	MachineID  *int64 `json:"machine_id,omitempty"`
}

// shiftEnd is when a shift on date ends, in the plant zone. A shift that crosses midnight ends the next day.
func shiftEnd(date, start, end string, loc *time.Location) (time.Time, error) {
	d, err := time.ParseInLocation("2006-01-02 15:04", date+" "+end, loc)
	if err != nil {
		return time.Time{}, err
	}
	if end <= start {
		d = d.AddDate(0, 0, 1)
	}
	return d, nil
}

// itemStatus decides what an overview cell shows.
func itemStatus(entryStatus, reopenReason string, hasEntry, ended bool) string {
	switch {
	case hasEntry && entryStatus == "submitted":
		return "submitted"
	case ended:
		return "missing"
	case hasEntry && reopenReason != "":
		return "reopened"
	case hasEntry:
		return "draft"
	default:
		return "todo"
	}
}

// Overview builds the grid. Admin only.
func (s *Service) Overview(ctx context.Context, plantID int64, date string) (Overview, error) {
	if date == "" {
		date = s.today()
	}
	if !validDay(date) || date == "" {
		v := &apperr.ValidationError{}
		v.Add("date", "Use a date like 2026-12-02.")
		return Overview{}, v
	}
	q := s.pool
	var exists bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM plants WHERE id = $1)`, plantID).Scan(&exists); err != nil {
		return Overview{}, err
	}
	if !exists {
		return Overview{}, apperr.New(apperr.ErrNotFound, "Plant not found.")
	}
	now := s.now().In(s.tz)
	out := Overview{Date: date, PlantID: plantID, Shifts: []OverviewShift{}, Rows: []OverviewRow{}, Warnings: []Warning{},
		Counts: map[string]int{"todo": 0, "draft": 0, "reopened": 0, "submitted": 0, "missing": 0}}

	// Shifts
	rows, err := q.Query(ctx, `SELECT id, code, name, to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI')
		FROM shifts WHERE plant_id = $1 AND active ORDER BY sort_order, code`, plantID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var sh OverviewShift
		if err := rows.Scan(&sh.ID, &sh.Code, &sh.Name, &sh.StartTime, &sh.EndTime); err != nil {
			rows.Close()
			return out, err
		}
		end, err := shiftEnd(date, sh.StartTime, sh.EndTime, s.tz)
		if err != nil {
			rows.Close()
			return out, err
		}
		sh.Ended = !now.Before(end)
		out.Shifts = append(out.Shifts, sh)
	}
	rows.Close()

	// Live logsheets per machine
	type ls struct {
		id         int64
		code, name string
	}
	byMachine := map[int64][]ls{}
	rows, err = q.Query(ctx, `
		SELECT lm.machine_id, l.id, l.code, l.name
		  FROM logsheet_machines lm
		  JOIN logsheets l ON l.id = lm.logsheet_id AND l.active AND l.plant_id = $1
		 WHERE EXISTS (SELECT 1 FROM logsheet_versions v WHERE v.logsheet_id = l.id AND v.status = 'published')
		 ORDER BY l.code`, plantID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var mid int64
		var x ls
		if err := rows.Scan(&mid, &x.id, &x.code, &x.name); err != nil {
			rows.Close()
			return out, err
		}
		byMachine[mid] = append(byMachine[mid], x)
	}
	rows.Close()

	// Entries of the day
	type key struct{ l, m, s int64 }
	type ent struct {
		id             int64
		status, reason string
	}
	entries := map[key]ent{}
	rows, err = q.Query(ctx, `
		SELECT e.logsheet_id, e.machine_id, e.shift_id, e.id, e.status, e.reopen_reason
		  FROM entries e JOIN machines m ON m.id = e.machine_id
		 WHERE m.plant_id = $1 AND e.entry_date = $2::date AND e.status <> 'void'`, plantID, date)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var k key
		var e ent
		if err := rows.Scan(&k.l, &k.m, &k.s, &e.id, &e.status, &e.reason); err != nil {
			rows.Close()
			return out, err
		}
		entries[k] = e
	}
	rows.Close()

	// Machines
	rows, err = q.Query(ctx, `SELECT id, code, name, process FROM machines WHERE plant_id = $1 AND active ORDER BY process, code`, plantID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var r OverviewRow
		if err := rows.Scan(&r.MachineID, &r.Code, &r.Name, &r.Process); err != nil {
			rows.Close()
			return out, err
		}
		list := byMachine[r.MachineID]
		if len(list) == 0 {
			mid := r.MachineID
			out.Warnings = append(out.Warnings, Warning{Kind: "machine_without_logsheet", MachineID: &mid,
				Message: fmt.Sprintf("Machine %s has no live logsheet.", r.Code)})
		}
		for _, sh := range out.Shifts {
			cell := OverviewCell{ShiftID: sh.ID, Items: []OverviewItem{}}
			for _, l := range list {
				e, has := entries[key{l.id, r.MachineID, sh.ID}]
				it := OverviewItem{LogsheetID: l.id, Code: l.code, Name: l.name, Status: itemStatus(e.status, e.reason, has, sh.Ended)}
				if has {
					id := e.id
					it.EntryID = &id
				}
				out.Counts[it.Status]++
				cell.Items = append(cell.Items, it)
			}
			r.Cells = append(r.Cells, cell)
		}
		out.Rows = append(out.Rows, r)
	}
	rows.Close()

	// Logsheet warnings
	rows, err = q.Query(ctx, `
		SELECT l.id, l.code,
		       EXISTS (SELECT 1 FROM logsheet_versions v WHERE v.logsheet_id = l.id AND v.status = 'published'),
		       EXISTS (SELECT 1 FROM logsheet_machines lm WHERE lm.logsheet_id = l.id)
		  FROM logsheets l WHERE l.plant_id = $1 AND l.active ORDER BY l.code`, plantID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var code string
		var published, hasMachine bool
		if err := rows.Scan(&id, &code, &published, &hasMachine); err != nil {
			return out, err
		}
		lid := id
		if !published {
			out.Warnings = append(out.Warnings, Warning{Kind: "logsheet_not_published", LogsheetID: &lid,
				Message: fmt.Sprintf("Logsheet %s has no published version.", code)})
		} else if !hasMachine {
			out.Warnings = append(out.Warnings, Warning{Kind: "logsheet_without_machine", LogsheetID: &lid,
				Message: fmt.Sprintf("Logsheet %s is live but on no machine.", code)})
		}
	}
	return out, rows.Err()
}
