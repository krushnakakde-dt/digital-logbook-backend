package users

import (
	"context"
	"errors"
	"testing"
	"time"

	"logsheet/internal/auth"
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
	auth  *auth.Service
	plant int64
	m1    int64
	m2    int64
	emp   int64
}

func setup(t *testing.T) env {
	t.Helper()
	pool := dbtest.Pool(t)
	plant := dbtest.Plant(t, pool)
	return env{
		ctx:   context.Background(),
		svc:   NewService(pool),
		auth:  auth.NewService(pool, time.Hour),
		plant: plant,
		m1:    dbtest.Machine(t, pool, plant, "M1"),
		m2:    dbtest.Machine(t, pool, plant, "M2"),
		emp:   dbtest.Employee(t, pool, plant, dbtest.Name("E")),
	}
}

func (e env) operator(t *testing.T) User {
	t.Helper()
	u, err := e.svc.Create(e.ctx, CreateInput{
		Username: dbtest.Name("op"), FullName: "Test Operator", Role: "operator",
		PlantID: &e.plant, EmployeeID: &e.emp, MachineIDs: []int64{e.m2, e.m1, e.m2}, Password: "secret-123",
	})
	if err != nil {
		t.Fatalf("create operator: %v", err)
	}
	return u
}

func TestCreateOperatorCanLogIn(t *testing.T) {
	e := setup(t)
	u := e.operator(t)
	if u.Role != "operator" || *u.PlantID != e.plant || *u.EmployeeID != e.emp || !u.Active {
		t.Fatalf("bad user: %+v", u)
	}
	if len(u.MachineIDs) != 2 || u.MachineIDs[0] != e.m1 || u.MachineIDs[1] != e.m2 {
		t.Fatalf("machines must be sorted and without repeats: %v", u.MachineIDs)
	}
	if _, err := e.auth.Login(e.ctx, u.Username, "secret-123", auth.ClientInfo{}); err != nil {
		t.Fatalf("the new operator must be able to log in: %v", err)
	}
}

func TestCreateRules(t *testing.T) {
	e := setup(t)
	pool := dbtest.Pool(t)
	other := dbtest.Plant(t, pool)
	otherMachine := dbtest.Machine(t, pool, other, "X1")
	u := e.operator(t)

	base := func() CreateInput {
		return CreateInput{Username: dbtest.Name("n"), FullName: "Test Person", Role: "operator", PlantID: &e.plant, Password: "secret-123"}
	}

	in := base()
	in.Username = u.Username
	_, err := e.svc.Create(e.ctx, in)
	fieldErr(t, err, "username")

	in = base()
	in.PlantID = nil
	_, err = e.svc.Create(e.ctx, in)
	fieldErr(t, err, "plant_id")

	in = base()
	in.Role = "boss"
	_, err = e.svc.Create(e.ctx, in)
	fieldErr(t, err, "role")

	in = base()
	in.Password = "short"
	_, err = e.svc.Create(e.ctx, in)
	fieldErr(t, err, "password")

	in = base()
	in.MachineIDs = []int64{otherMachine}
	_, err = e.svc.Create(e.ctx, in)
	fieldErr(t, err, "machine_ids")

	in = base()
	in.EmployeeID = &e.emp // already linked to u
	_, err = e.svc.Create(e.ctx, in)
	fieldErr(t, err, "employee_id")

	otherEmp := dbtest.Employee(t, pool, other, dbtest.Name("E"))
	in = base()
	in.EmployeeID = &otherEmp
	_, err = e.svc.Create(e.ctx, in)
	fieldErr(t, err, "employee_id")

	// An admin may have no plant, and machines are ignored for admins.
	in = base()
	in.Role, in.PlantID, in.MachineIDs = "admin", nil, []int64{e.m1}
	a, err := e.svc.Create(e.ctx, in)
	if err != nil || len(a.MachineIDs) != 0 {
		t.Fatalf("admin without plant: %v %+v", err, a)
	}
}

func TestUpdateAndDeactivateEndsSessions(t *testing.T) {
	e := setup(t)
	u := e.operator(t)
	sess, err := e.auth.Login(e.ctx, u.Username, "secret-123", auth.ClientInfo{})
	if err != nil {
		t.Fatal(err)
	}
	admin := &middleware.Principal{UserID: -1, Role: "admin"}

	got, err := e.svc.Update(e.ctx, admin, u.ID, UpdateInput{
		FullName: "Renamed", Role: "operator", PlantID: &e.plant, EmployeeID: &e.emp, MachineIDs: nil, Active: true,
	})
	if err != nil || got.FullName != "Renamed" || len(got.MachineIDs) != 0 {
		t.Fatalf("update: %v %+v", err, got)
	}
	if _, err := e.auth.Me(e.ctx, sess.Token); err != nil {
		t.Fatalf("a plain edit must keep the session: %v", err)
	}

	got, err = e.svc.Update(e.ctx, admin, u.ID, UpdateInput{FullName: "Renamed", Role: "operator", PlantID: &e.plant, Active: false})
	if err != nil || got.Active || got.EmployeeID != nil {
		t.Fatalf("deactivate: %v %+v", err, got)
	}
	if _, err := e.auth.Me(e.ctx, sess.Token); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Fatalf("deactivated user must lose the session, got %v", err)
	}
	if _, err := e.auth.Login(e.ctx, u.Username, "secret-123", auth.ClientInfo{}); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Fatalf("deactivated user must not log in, got %v", err)
	}
}

func TestAdminSelfProtection(t *testing.T) {
	e := setup(t)
	a, err := e.svc.Create(e.ctx, CreateInput{Username: dbtest.Name("adm"), FullName: "Test Admin", Role: "admin", Password: "secret-123"})
	if err != nil {
		t.Fatal(err)
	}
	me := &middleware.Principal{UserID: a.ID, Role: "admin"}

	_, err = e.svc.Update(e.ctx, me, a.ID, UpdateInput{FullName: "Test Admin", Role: "admin", Active: false})
	fieldErr(t, err, "active")

	_, err = e.svc.Update(e.ctx, me, a.ID, UpdateInput{FullName: "Test Admin", Role: "operator", PlantID: &e.plant, Active: true})
	fieldErr(t, err, "role")
}

func TestResetPassword(t *testing.T) {
	e := setup(t)
	u := e.operator(t)
	sess, _ := e.auth.Login(e.ctx, u.Username, "secret-123", auth.ClientInfo{})

	fieldErr(t, e.svc.ResetPassword(e.ctx, u.ID, "short"), "password")
	if err := e.svc.ResetPassword(e.ctx, 999999999, "new-secret-1"); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("missing user: want not found, got %v", err)
	}
	if err := e.svc.ResetPassword(e.ctx, u.ID, "new-secret-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.auth.Me(e.ctx, sess.Token); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Fatalf("reset must end sessions, got %v", err)
	}
	if _, err := e.auth.Login(e.ctx, u.Username, "new-secret-1", auth.ClientInfo{}); err != nil {
		t.Fatalf("login with new password: %v", err)
	}
}

func TestListSearch(t *testing.T) {
	e := setup(t)
	u := e.operator(t)
	got, err := e.svc.List(e.ctx, ListFilter{Search: u.Username})
	if err != nil || len(got) != 1 || got[0].ID != u.ID {
		t.Fatalf("search by username: %v %+v", err, got)
	}
}
