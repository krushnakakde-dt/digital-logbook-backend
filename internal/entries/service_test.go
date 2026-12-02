package entries

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"logsheet/internal/auth"
	"logsheet/internal/defs"
	"logsheet/internal/engine"
	"logsheet/internal/masters"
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

type env struct {
	ctx        context.Context
	svc        *Service
	op         *middleware.Principal
	logsheetID int64
	machine    int64
	other      int64
	shift      int64
	date       string
}

func ptr(f float64) *float64 { return &f }

// setup builds a plant, two machines, a shift, an operator (password secret-123)
// and a published logsheet with a header form and a downtime matrix.
func setup(t *testing.T) env {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.Pool(t)
	plant := dbtest.Plant(t, pool)
	m1 := dbtest.Machine(t, pool, plant, "RBD-1")
	m2 := dbtest.Machine(t, pool, plant, "RBD-2")
	var shift int64
	if err := pool.QueryRow(ctx, `INSERT INTO shifts (plant_id, code, name, start_time, end_time) VALUES ($1, '1', 'Shift 1', '06:00', '14:00') RETURNING id`, plant).Scan(&shift); err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("secret-123")
	var opID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, role, plant_id, password_hash) VALUES ($1, 'Test Operator', 'operator', $2, $3) RETURNING id`,
		dbtest.Name("op"), plant, hash).Scan(&opID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_machines (user_id, machine_id) VALUES ($1, $2)`, opID, m1); err != nil {
		t.Fatal(err)
	}

	ms := masters.NewService(pool)
	ds := defs.NewService(pool, ms)
	admin := &middleware.Principal{UserID: dbtest.User(t, pool, "admin", nil), Role: "admin"}
	l, err := ds.Create(ctx, admin, defs.LogsheetInput{Code: strings.ToUpper(dbtest.Name("E")), Name: "Rod Breakdown", PlantID: plant})
	if err != nil {
		t.Fatal(err)
	}
	vid := *l.DraftVersionID
	common, _ := ds.CreateForm(ctx, admin, vid, defs.FormInput{Name: "Common", Layout: "header"})
	for _, f := range []defs.FieldInput{
		{Key: "machine", Label: "Machine", Type: "lookup", MasterRef: "machines", AutoFill: "machine"},
		{Key: "date", Label: "Date", Type: "date", AutoFill: "date"},
		{Key: "operator", Label: "Operator", Type: "text", AutoFill: "operator"},
		{Key: "speed", Label: "Line speed", Type: "number", Required: true, Min: ptr(0), Max: ptr(30), ReportTag: "reading"},
		{Key: "sign", Label: "Operator sign", Type: "signature"},
	} {
		if _, err := ds.CreateField(ctx, admin, common.ID, f); err != nil {
			t.Fatalf("%s: %v", f.Key, err)
		}
	}
	idle, _ := ds.CreateForm(ctx, admin, vid, defs.FormInput{Name: "Idle", Layout: "matrix", MatrixRows: []engine.MatrixRow{{Label: "No Plan"}, {Label: "No Power"}}})
	for _, f := range []defs.FieldInput{
		{Key: "from", Label: "From", Type: "time", Required: true},
		{Key: "to", Label: "To", Type: "time", Required: true},
		{Key: "hrs", Label: "Hours", Type: "duration", Formula: "duration(from, to)", ShowTotal: true, ReportTag: "downtime_hours"},
	} {
		if _, err := ds.CreateField(ctx, admin, idle.ID, f); err != nil {
			t.Fatalf("%s: %v", f.Key, err)
		}
	}
	if _, err := ds.SetMachines(ctx, admin, l.ID, []int64{m1, m2}); err != nil {
		t.Fatal(err)
	}
	if _, err := ds.Publish(ctx, admin, vid); err != nil {
		t.Fatal(err)
	}

	tz, _ := time.LoadLocation("Asia/Kolkata")
	svc := NewService(pool, defs.NewLoader(ds), ms, auth.NewService(pool, time.Hour), tz)
	return env{
		ctx: ctx, svc: svc, logsheetID: l.ID, machine: m1, other: m2, shift: shift,
		op:   &middleware.Principal{UserID: opID, Role: "operator", PlantID: &plant},
		date: time.Now().In(tz).Format("2006-01-02"),
	}
}

func TestFillSaveSubmit(t *testing.T) {
	e := setup(t)
	in := OpenInput{LogsheetID: e.logsheetID, MachineID: e.machine, ShiftID: e.shift, Date: e.date}

	today, err := e.svc.Today(e.ctx, e.op, e.machine, e.shift, e.date)
	if err != nil || len(today) != 1 || today[0].Status != "todo" {
		t.Fatalf("today before open: %v %+v", err, today)
	}

	d, err := e.svc.Open(e.ctx, e.op, in)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if d.Status != "draft" || d.Rev != 1 || d.Data["F01"].(map[string]any)["machine"] != "RBD-1" ||
		d.Data["F01"].(map[string]any)["operator"] != "Test Operator" || d.Data["F01"].(map[string]any)["date"] != e.date {
		t.Fatalf("new entry must have app values: %+v", d.Data)
	}
	again, err := e.svc.Open(e.ctx, e.op, in)
	if err != nil || again.ID != d.ID {
		t.Fatalf("opening twice must return the same entry: %v %d %d", err, again.ID, d.ID)
	}

	data := engine.Data{
		"F01": map[string]any{"speed": "45", "machine": "HACK"},
		"F02": map[string]any{"rows": map[string]any{"NO_PLAN": map[string]any{"from": "06:00", "to": "07:30"}}},
		"F99": map[string]any{"junk": 1},
	}
	if _, err := e.svc.Save(e.ctx, e.op, d.ID, SaveInput{Data: data, LockVersion: d.LockVersion + 5}); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("stale save: want conflict, got %v", err)
	}
	res, err := e.svc.Save(e.ctx, e.op, d.ID, SaveInput{Data: data, LockVersion: d.LockVersion})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	f01 := res.Data["F01"].(map[string]any)
	f02 := res.Data["F02"].(map[string]any)
	if res.LockVersion != d.LockVersion+1 || f01["machine"] != "RBD-1" || f01["speed"] != 45.0 || res.Data["F99"] != nil ||
		f02["totals"].(map[string]any)["hrs"] != 1.5 {
		t.Fatalf("save must clean and compute: %+v", res.Data)
	}
	if len(res.Issues) != 1 || res.Issues[0].Path != "F01.speed" {
		t.Fatalf("draft issues: want only F01.speed (out of range), got %+v", res.Issues)
	}

	today, _ = e.svc.Today(e.ctx, e.op, e.machine, e.shift, e.date)
	if today[0].Status != "draft" || *today[0].EntryID != d.ID {
		t.Fatalf("today after save: %+v", today)
	}

	// Submit: wrong password, then rule problems, then success.
	_, err = e.svc.Submit(e.ctx, e.op, d.ID, SubmitInput{Data: res.Data, LockVersion: res.LockVersion, Password: "nope-nope"})
	fieldErr(t, err, "password")
	_, err = e.svc.Submit(e.ctx, e.op, d.ID, SubmitInput{Data: res.Data, LockVersion: res.LockVersion, Password: "secret-123"})
	fieldErr(t, err, "F01.speed")

	f01["speed"] = 12
	done, err := e.svc.Submit(e.ctx, e.op, d.ID, SubmitInput{Data: res.Data, LockVersion: res.LockVersion, Password: "secret-123"})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	sig, _ := done.Data["F01"].(map[string]any)["sign"].(map[string]any)
	if done.Status != "submitted" || done.SubmittedAt == nil || sig["name"] != "Test Operator" {
		t.Fatalf("submitted entry with signature: %s %+v", done.Status, done.Data["F01"])
	}
	if _, err := e.svc.Save(e.ctx, e.op, d.ID, SaveInput{Data: res.Data, LockVersion: done.LockVersion}); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("save after submit: want conflict, got %v", err)
	}

	hist, err := e.svc.History(e.ctx, e.op, 7)
	if err != nil || len(hist) != 1 || hist[0].Status != "submitted" {
		t.Fatalf("history: %v %+v", err, hist)
	}
}

func TestFillRules(t *testing.T) {
	e := setup(t)
	if _, err := e.svc.Open(e.ctx, e.op, OpenInput{LogsheetID: e.logsheetID, MachineID: e.other, ShiftID: e.shift, Date: e.date}); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("machine not allowed: want forbidden, got %v", err)
	}
	_, err := e.svc.Open(e.ctx, e.op, OpenInput{LogsheetID: e.logsheetID, MachineID: e.machine, ShiftID: e.shift, Date: "2999-01-01"})
	fieldErr(t, err, "date")
	admin := &middleware.Principal{UserID: e.op.UserID, Role: "admin"}
	if _, err := e.svc.Open(e.ctx, admin, OpenInput{LogsheetID: e.logsheetID, MachineID: e.machine, ShiftID: e.shift, Date: e.date}); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("admin open: want forbidden, got %v", err)
	}
}
