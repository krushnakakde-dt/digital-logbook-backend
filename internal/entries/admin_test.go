package entries

import (
	"errors"
	"testing"
	"time"

	"logsheet/internal/engine"
	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/middleware"
)

// submitOne opens, fills and submits an entry; it returns the entry id.
func submitOne(t *testing.T, e env) int64 {
	t.Helper()
	d, err := e.svc.Open(e.ctx, e.op, OpenInput{LogsheetID: e.logsheetID, MachineID: e.machine, ShiftID: e.shift, Date: e.date})
	if err != nil {
		t.Fatal(err)
	}
	data := engine.Data{"F01": map[string]any{"speed": 10}}
	if _, err := e.svc.Submit(e.ctx, e.op, d.ID, SubmitInput{Data: data, LockVersion: d.LockVersion, Password: "secret-123"}); err != nil {
		t.Fatalf("submit: %v", err)
	}
	return d.ID
}

func TestReopenAndVoid(t *testing.T) {
	e := setup(t)
	admin := &middleware.Principal{UserID: e.op.UserID, Role: "admin"} // any user id works for the log
	id := submitOne(t, e)

	_, err := e.svc.Reopen(e.ctx, admin, id, ReasonInput{Reason: "  "})
	fieldErr(t, err, "reason")

	d, err := e.svc.Reopen(e.ctx, admin, id, ReasonInput{Reason: "Wrong coil weight"})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if d.Status != "draft" || d.ReopenReason != "Wrong coil weight" {
		t.Fatalf("reopened entry: %s %q", d.Status, d.ReopenReason)
	}
	if _, err := e.svc.Reopen(e.ctx, admin, id, ReasonInput{Reason: "again"}); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("reopen a draft: want conflict, got %v", err)
	}

	// The operator sees it as reopened, edits and submits again; the reason is cleared.
	today, _ := e.svc.Today(e.ctx, e.op, e.machine, e.shift, e.date)
	if today[0].Status != "reopened" || today[0].ReopenReason != "Wrong coil weight" {
		t.Fatalf("operator must see reopened with reason: %+v", today[0])
	}
	d2, err := e.svc.Submit(e.ctx, e.op, id, SubmitInput{Data: d.Data, LockVersion: d.LockVersion, Password: "secret-123"})
	if err != nil || d2.Status != "submitted" || d2.ReopenReason != "" {
		t.Fatalf("submit after reopen: %v %s %q", err, d2.Status, d2.ReopenReason)
	}

	// Void frees the slot: a new entry can be opened for the same logsheet, machine, date and shift.
	v, err := e.svc.Void(e.ctx, admin, id, ReasonInput{Reason: "Duplicate"})
	if err != nil || v.Status != "void" || v.VoidReason != "Duplicate" {
		t.Fatalf("void: %v %+v", err, v.Entry)
	}
	if _, err := e.svc.Void(e.ctx, admin, id, ReasonInput{Reason: "x"}); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("void twice: want conflict, got %v", err)
	}
	fresh, err := e.svc.Open(e.ctx, e.op, OpenInput{LogsheetID: e.logsheetID, MachineID: e.machine, ShiftID: e.shift, Date: e.date})
	if err != nil || fresh.ID == id || fresh.Status != "draft" {
		t.Fatalf("slot must be free after void: %v %d", err, fresh.ID)
	}

	// The change log shows every step, newest first.
	log, err := e.svc.Log(e.ctx, admin, id)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, it := range log {
		actions = append(actions, it.Action)
	}
	want := []string{"void", "submit", "reopen", "submit", "create"}
	if len(actions) != len(want) {
		t.Fatalf("log actions: want %v, got %v", want, actions)
	}
	for i := range want {
		if actions[i] != want[i] {
			t.Fatalf("log actions: want %v, got %v", want, actions)
		}
	}
	if log[0].Reason != "Duplicate" || log[2].Reason != "Wrong coil weight" {
		t.Fatalf("log reasons: %+v", log)
	}
}

func TestSearch(t *testing.T) {
	e := setup(t)
	id := submitOne(t, e)
	res, err := e.svc.Search(e.ctx, SearchFilter{LogsheetID: &e.logsheetID})
	if err != nil || res.Total != 1 || res.Rows[0].ID != id || res.Rows[0].Status != "submitted" {
		t.Fatalf("search by logsheet: %v %+v", err, res)
	}
	res, _ = e.svc.Search(e.ctx, SearchFilter{LogsheetID: &e.logsheetID, Status: "draft"})
	if res.Total != 0 {
		t.Fatalf("status filter: want 0, got %d", res.Total)
	}
	res, _ = e.svc.Search(e.ctx, SearchFilter{LogsheetID: &e.logsheetID, OperatorID: &e.op.UserID, DateFrom: e.date, DateTo: e.date})
	if res.Total != 1 {
		t.Fatalf("operator + date filter: want 1, got %d", res.Total)
	}
	_, err = e.svc.Search(e.ctx, SearchFilter{DateFrom: "02-12-2026"})
	fieldErr(t, err, "date_from")
}

func TestOverview(t *testing.T) {
	e := setup(t)
	var plantID int64
	if err := e.svc.pool.QueryRow(e.ctx, `SELECT plant_id FROM machines WHERE id = $1`, e.machine).Scan(&plantID); err != nil {
		t.Fatal(err)
	}
	// Pretend it is 15:00 so shift 1 (06–14) is over.
	tz := e.svc.tz
	e.svc.now = func() time.Time {
		d, _ := time.ParseInLocation("2006-01-02 15:04", e.date+" 15:00", tz)
		return d
	}
	ov, err := e.svc.Overview(e.ctx, plantID, e.date)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Shifts) != 1 || !ov.Shifts[0].Ended || len(ov.Rows) != 2 {
		t.Fatalf("grid shape: %+v", ov)
	}
	if ov.Counts["missing"] != 2 {
		t.Fatalf("both machines must be missing after the shift: %+v", ov.Counts)
	}
	submitOneAt := func() {
		e.svc.now = time.Now // submit needs a real "today"
		submitOne(t, e)
		e.svc.now = func() time.Time {
			d, _ := time.ParseInLocation("2006-01-02 15:04", e.date+" 15:00", tz)
			return d
		}
	}
	submitOneAt()
	ov, _ = e.svc.Overview(e.ctx, plantID, e.date)
	if ov.Counts["submitted"] != 1 || ov.Counts["missing"] != 1 {
		t.Fatalf("after submit: %+v", ov.Counts)
	}
	if _, err := e.svc.Overview(e.ctx, 999999999, e.date); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("unknown plant: want not found, got %v", err)
	}
}

func TestItemStatus(t *testing.T) {
	cases := []struct {
		status, reason string
		has, ended     bool
		want           string
	}{
		{"", "", false, false, "todo"},
		{"", "", false, true, "missing"},
		{"draft", "", true, false, "draft"},
		{"draft", "", true, true, "missing"},
		{"draft", "fix it", true, false, "reopened"},
		{"submitted", "", true, true, "submitted"},
	}
	for _, c := range cases {
		if got := itemStatus(c.status, c.reason, c.has, c.ended); got != c.want {
			t.Errorf("%+v: want %s, got %s", c, c.want, got)
		}
	}
	loc, _ := time.LoadLocation("Asia/Kolkata")
	end, _ := shiftEnd("2026-12-02", "22:00", "06:00", loc)
	if end.Format("2006-01-02 15:04") != "2026-12-03 06:00" {
		t.Fatalf("night shift ends next day: %s", end)
	}
}
