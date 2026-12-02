package entries

import (
	"context"
	"testing"

	"logsheet/internal/engine"
	"logsheet/internal/platform/middleware"
	"logsheet/internal/reports"
)

func countRows(t *testing.T, e env, table string, entryID int64) int {
	t.Helper()
	var n int
	if err := e.svc.pool.QueryRow(e.ctx, "SELECT count(*) FROM "+table+" WHERE entry_id = $1", entryID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Submit fills the report tables, reopen and void clear them, and the report queries read them.
func TestSubmitFillsReports(t *testing.T) {
	e := setup(t)
	e.svc.SetRecorder(reports.Recorder{})
	d, err := e.svc.Open(e.ctx, e.op, OpenInput{LogsheetID: e.logsheetID, MachineID: e.machine, ShiftID: e.shift, Date: e.date})
	if err != nil {
		t.Fatal(err)
	}
	data := engine.Data{
		"F01": map[string]any{"speed": 12},
		"F02": map[string]any{"rows": map[string]any{
			"NO_PLAN":  map[string]any{"from": "06:00", "to": "07:30"},
			"NO_POWER": map[string]any{"from": "10:00", "to": "10:30"},
		}},
	}
	res, err := e.svc.Save(e.ctx, e.op, d.ID, SaveInput{Data: data, LockVersion: d.LockVersion})
	if err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, e, "rpt_downtime", d.ID); n != 0 {
		t.Fatalf("a draft must not write report rows, got %d", n)
	}
	done, err := e.svc.Submit(e.ctx, e.op, d.ID, SubmitInput{Data: res.Data, LockVersion: res.LockVersion, Password: "secret-123"})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if n := countRows(t, e, "rpt_downtime", d.ID); n != 2 {
		t.Fatalf("downtime rows after submit: want 2, got %d", n)
	}
	if n := countRows(t, e, "rpt_readings", d.ID); n != 1 {
		t.Fatalf("reading rows after submit: want 1, got %d", n)
	}

	// The report service sees the rows (filtered by this test's own machine).
	rs := reports.NewService(e.svc.pool, e.svc.tz, "Asia/Kolkata")
	rep, err := rs.Run(context.Background(), reports.NameDowntime, reports.Filter{From: e.date, To: e.date, MachineID: &e.machine})
	if err != nil || len(rep.Rows) != 2 || rep.Rows[0]["group"] != "No Plan" || rep.Rows[0]["hours"] != 1.5 || rep.Rows[0]["cumulative"] != 75.0 {
		t.Fatalf("downtime pareto: %v %+v", err, rep.Rows)
	}
	comp, err := rs.Run(context.Background(), reports.NameCompliance, reports.Filter{From: e.date, To: e.date, MachineID: &e.machine})
	if err != nil || len(comp.Rows) != 1 || comp.Rows[0]["filled"] != 1.0 || comp.Rows[0]["expected"] != 1.0 {
		t.Fatalf("compliance: %v %+v", err, comp.Rows)
	}
	if b, err := ExcelBytes(done); err != nil || len(b) < 1000 {
		t.Fatalf("entry excel: %v (%d bytes)", err, len(b))
	}
	if _, err := reports.XLSX(rep); err != nil {
		t.Fatalf("excel: %v", err)
	}

	admin := &middleware.Principal{UserID: done.CreatedBy, Role: "admin"}
	if _, err := e.svc.Reopen(e.ctx, admin, d.ID, ReasonInput{Reason: "fix"}); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if n := countRows(t, e, "rpt_downtime", d.ID) + countRows(t, e, "rpt_readings", d.ID); n != 0 {
		t.Fatalf("reopen must clear report rows, got %d", n)
	}
}
