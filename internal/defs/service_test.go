package defs

import (
	"context"
	"errors"
	"strings"
	"testing"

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
	ctx   context.Context
	svc   *Service
	admin *middleware.Principal
	plant int64
}

func setup(t *testing.T) env {
	t.Helper()
	pool := dbtest.Pool(t)
	uid := dbtest.User(t, pool, "admin", nil)
	return env{
		ctx:   context.Background(),
		svc:   NewService(pool, masters.NewService(pool)),
		admin: &middleware.Principal{UserID: uid, Role: "admin"},
		plant: dbtest.Plant(t, pool),
	}
}

func (e env) logsheet(t *testing.T) LogsheetDetail {
	t.Helper()
	l, err := e.svc.Create(e.ctx, e.admin, LogsheetInput{
		Code: strings.ToLower(dbtest.Name("T")), Name: "Rod Breakdown", PlantID: e.plant, Process: "RBD",
	})
	if err != nil {
		t.Fatalf("create logsheet: %v", err)
	}
	return l
}

func ptr(f float64) *float64 { return &f }

func TestCreateLogsheetStartsWithDraftRev1(t *testing.T) {
	e := setup(t)
	l := e.logsheet(t)
	if l.Code != strings.ToUpper(l.Code) || l.Frequency != "shift" {
		t.Fatalf("code must be upper case and frequency default to shift: %+v", l.Logsheet)
	}
	if len(l.Versions) != 1 || l.Versions[0].Rev != 1 || l.Versions[0].Status != "draft" || l.DraftRev == nil || l.LiveRev != nil {
		t.Fatalf("want one draft Rev 1: %+v", l.Versions)
	}
	_, err := e.svc.Create(e.ctx, e.admin, LogsheetInput{Code: l.Code, Name: "Again", PlantID: e.plant})
	fieldErr(t, err, "code")
	_, err = e.svc.Create(e.ctx, e.admin, LogsheetInput{Code: "x", Name: "", PlantID: 0})
	fieldErr(t, err, "code")
}

func TestDesignPublishAndFreeze(t *testing.T) {
	e := setup(t)
	l := e.logsheet(t)
	vid := *l.DraftVersionID

	common, err := e.svc.CreateForm(e.ctx, e.admin, vid, FormInput{Name: "Common", Layout: "header"})
	if err != nil {
		t.Fatal(err)
	}
	if common.Code != "F01" {
		t.Fatalf("first form code must be F01, got %s", common.Code)
	}

	// Publishing a form without fields fails, with the problem in the 422 list.
	_, err = e.svc.Publish(e.ctx, e.admin, vid)
	fieldErr(t, err, "F01")

	if _, err := e.svc.CreateField(e.ctx, e.admin, common.ID, FieldInput{Key: "machine", Label: "Machine no", Type: "lookup", MasterRef: "machines", AutoFill: "machine"}); err != nil {
		t.Fatal(err)
	}
	speed, err := e.svc.CreateField(e.ctx, e.admin, common.ID, FieldInput{Key: "speed", Label: "Line speed", Type: "number", Unit: "m/s", Min: ptr(0), Max: ptr(30), Options: []string{"ignored"}})
	if err != nil {
		t.Fatal(err)
	}
	if speed.Part != "header" || len(speed.Options) != 0 {
		t.Fatalf("part must default to header and options be dropped for numbers: %+v", speed)
	}

	// Field rules on save.
	_, err = e.svc.CreateField(e.ctx, e.admin, common.ID, FieldInput{Key: "speed", Label: "Again", Type: "text"})
	fieldErr(t, err, "key")
	_, err = e.svc.CreateField(e.ctx, e.admin, common.ID, FieldInput{Key: "col", Label: "Col", Type: "text", Part: "table"})
	fieldErr(t, err, "part")
	_, err = e.svc.CreateField(e.ctx, e.admin, common.ID, FieldInput{Key: "hrs", Label: "Hours", Type: "calc", Formula: "a >"})
	fieldErr(t, err, "formula")
	_, err = e.svc.CreateField(e.ctx, e.admin, common.ID, FieldInput{Key: "lo", Label: "Lo", Type: "number", Min: ptr(5), Max: ptr(1)})
	fieldErr(t, err, "max")

	idle, err := e.svc.CreateForm(e.ctx, e.admin, vid, FormInput{Name: "Idle time", Layout: "matrix",
		MatrixRows: []engine.MatrixRow{{Label: "No Plan"}, {Label: "Mech. Maintenance"}}})
	if err != nil {
		t.Fatal(err)
	}
	if idle.Code != "F02" || idle.MatrixRows[1].Key != "MECH_MAINTENANCE" {
		t.Fatalf("matrix row keys come from labels: %+v", idle.MatrixRows)
	}
	for _, f := range []FieldInput{
		{Key: "from", Label: "From", Type: "time"},
		{Key: "to", Label: "To", Type: "time"},
		{Key: "hrs", Label: "Hours", Type: "duration", Formula: "duration(from, to)", ShowTotal: true},
	} {
		if _, err := e.svc.CreateField(e.ctx, e.admin, idle.ID, f); err != nil {
			t.Fatalf("%s: %v", f.Key, err)
		}
	}

	if issues, err := e.svc.Check(e.ctx, vid); err != nil || len(issues) != 0 {
		t.Fatalf("want no issues, got %v %v", issues, err)
	}
	if err := e.svc.ReorderForms(e.ctx, e.admin, vid, []int64{idle.ID, common.ID}); err != nil {
		t.Fatal(err)
	}
	pub, err := e.svc.Publish(e.ctx, e.admin, vid)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if pub.Status != "published" || pub.Forms[0].Code != "F02" {
		t.Fatalf("published version, idle form first: %s %s", pub.Status, pub.Forms[0].Code)
	}

	// A published version is frozen.
	if _, err := e.svc.CreateField(e.ctx, e.admin, common.ID, FieldInput{Key: "late", Label: "Late", Type: "text"}); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("edit after publish: want conflict, got %v", err)
	}
	if err := e.svc.DeleteForm(e.ctx, e.admin, common.ID); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("delete after publish: want conflict, got %v", err)
	}

	// New revision copies everything; publishing it retires Rev 1.
	rev2, err := e.svc.NewRevision(e.ctx, e.admin, l.ID, vid)
	if err != nil {
		t.Fatal(err)
	}
	if rev2.Rev != 2 || rev2.FormCount != 2 || rev2.FieldCount != 5 || *rev2.BasedOnRev != 1 {
		t.Fatalf("rev 2 must be a full copy: %+v", rev2)
	}
	if _, err := e.svc.NewRevision(e.ctx, e.admin, l.ID, vid); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("second draft: want conflict, got %v", err)
	}
	if _, err := e.svc.Publish(e.ctx, e.admin, rev2.ID); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Get(e.ctx, l.ID)
	if *d.LiveRev != 2 || d.Versions[1].Status != "retired" {
		t.Fatalf("rev 2 live, rev 1 retired: %+v", d.Versions)
	}
}

func TestMachines(t *testing.T) {
	e := setup(t)
	pool := dbtest.Pool(t)
	l := e.logsheet(t)
	m1 := dbtest.Machine(t, pool, e.plant, "M1")
	other := dbtest.Machine(t, pool, dbtest.Plant(t, pool), "X1")
	d, err := e.svc.SetMachines(e.ctx, e.admin, l.ID, []int64{m1, m1})
	if err != nil || len(d.MachineIDs) != 1 || d.MachineCount != 1 {
		t.Fatalf("set machines: %v %+v", err, d.MachineIDs)
	}
	_, err = e.svc.SetMachines(e.ctx, e.admin, l.ID, []int64{other})
	fieldErr(t, err, "machine_ids")
}
