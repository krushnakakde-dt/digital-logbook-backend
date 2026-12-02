package users

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logsheet/internal/auth"
	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/db"
	"logsheet/internal/platform/middleware"
)

type Service struct {
	pool *pgxpool.Pool
	repo repo
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

var errNotFound = apperr.New(apperr.ErrNotFound, "User not found.")

func (s *Service) List(ctx context.Context, f ListFilter) ([]User, error) {
	f.Search = strings.TrimSpace(f.Search)
	return s.repo.list(ctx, s.pool, f)
}

func (s *Service) Get(ctx context.Context, id int64) (User, error) {
	u, err := s.repo.byID(ctx, s.pool, id)
	if db.IsNoRows(err) {
		return User{}, errNotFound
	}
	return u, err
}

// profile is the part shared by create and update.
type profile struct {
	FullName   string
	Role       string
	PlantID    *int64
	EmployeeID *int64
	MachineIDs []int64
}

// checkProfile cleans and checks the shared fields. userID is 0 for a new user.
func (s *Service) checkProfile(ctx context.Context, p *profile, userID int64, v *apperr.ValidationError) error {
	p.FullName = strings.TrimSpace(p.FullName)
	if p.FullName == "" {
		v.Add("full_name", "Enter the full name.")
	} else if len(p.FullName) > 100 {
		v.Add("full_name", "Use at most 100 characters.")
	}

	if p.Role != "admin" && p.Role != "operator" {
		v.Add("role", "Choose admin or operator.")
	}

	if p.PlantID != nil && *p.PlantID == 0 {
		p.PlantID = nil
	}
	if p.EmployeeID != nil && *p.EmployeeID == 0 {
		p.EmployeeID = nil
	}

	plantOK := false
	if p.PlantID == nil {
		if p.Role == "operator" {
			v.Add("plant_id", "An operator needs a plant.")
		}
	} else if ok, err := s.repo.plantActive(ctx, s.pool, *p.PlantID); err != nil {
		return err
	} else if !ok {
		v.Add("plant_id", "This plant does not exist or is inactive.")
	} else {
		plantOK = true
	}

	if p.EmployeeID != nil {
		ePlant, eActive, linkedTo, err := s.repo.employee(ctx, s.pool, *p.EmployeeID, userID)
		switch {
		case db.IsNoRows(err):
			v.Add("employee_id", "This employee does not exist.")
		case err != nil:
			return err
		case !eActive:
			v.Add("employee_id", "This employee is inactive.")
		case p.PlantID == nil || ePlant != *p.PlantID:
			v.Add("employee_id", "The employee must be in the user's plant.")
		case linkedTo != 0:
			v.Add("employee_id", "This employee is already linked to another user.")
		}
	}

	// Allowed machines only matter for operators.
	if p.Role != "operator" {
		p.MachineIDs = nil
	}
	ids := slices.Compact(slices.Sorted(slices.Values(p.MachineIDs)))
	p.MachineIDs = ids
	if len(ids) > 0 && plantOK {
		n, err := s.repo.machinesInPlant(ctx, s.pool, *p.PlantID, ids)
		if err != nil {
			return err
		}
		if n != len(ids) {
			v.Add("machine_ids", "Every machine must be an active machine of the user's plant.")
		}
	}
	return nil
}

func usernameTakenErr() error {
	v := &apperr.ValidationError{}
	v.Add("username", "This username is already taken.")
	return v
}

// Create adds a user.
func (s *Service) Create(ctx context.Context, in CreateInput) (User, error) {
	in.Username = strings.TrimSpace(in.Username)
	var v apperr.ValidationError
	if err := auth.ValidateUsername(in.Username); err != nil {
		v.Add("username", err.Error())
	} else if taken, err := s.repo.usernameTaken(ctx, s.pool, in.Username); err != nil {
		return User{}, err
	} else if taken {
		v.Add("username", "This username is already taken.")
	}
	if err := auth.ValidatePassword(in.Password); err != nil {
		v.Add("password", err.Error())
	}
	p := profile{FullName: in.FullName, Role: in.Role, PlantID: in.PlantID, EmployeeID: in.EmployeeID, MachineIDs: in.MachineIDs}
	if err := s.checkProfile(ctx, &p, 0, &v); err != nil {
		return User{}, err
	}
	if err := v.OrNil(); err != nil {
		return User{}, err
	}

	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return User{}, err
	}
	in.FullName, in.Role, in.PlantID, in.EmployeeID, in.MachineIDs = p.FullName, p.Role, p.PlantID, p.EmployeeID, p.MachineIDs

	var id int64
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if id, err = s.repo.insert(ctx, tx, in, hash); err != nil {
			return err
		}
		return s.repo.setMachines(ctx, tx, id, in.MachineIDs)
	})
	if db.IsUniqueViolation(err) { // a race with another create
		return User{}, usernameTakenErr()
	}
	if err != nil {
		return User{}, err
	}
	return s.Get(ctx, id)
}

// Update changes a user. actor is the admin making the change.
func (s *Service) Update(ctx context.Context, actor *middleware.Principal, id int64, in UpdateInput) (User, error) {
	cur, err := s.Get(ctx, id)
	if err != nil {
		return User{}, err
	}
	var v apperr.ValidationError
	p := profile{FullName: in.FullName, Role: in.Role, PlantID: in.PlantID, EmployeeID: in.EmployeeID, MachineIDs: in.MachineIDs}
	if err := s.checkProfile(ctx, &p, id, &v); err != nil {
		return User{}, err
	}

	// Do not lock yourself out, and keep at least one active admin.
	if actor != nil && actor.UserID == id {
		if !in.Active {
			v.Add("active", "You cannot deactivate yourself.")
		}
		if p.Role != cur.Role {
			v.Add("role", "You cannot change your own role.")
		}
	}
	losesAdmin := cur.Role == "admin" && cur.Active && (p.Role != "admin" || !in.Active)
	if losesAdmin {
		n, err := s.repo.otherActiveAdmins(ctx, s.pool, id)
		if err != nil {
			return User{}, err
		}
		if n == 0 {
			v.Add("role", "This is the last active admin. Make another admin first.")
		}
	}
	if err := v.OrNil(); err != nil {
		return User{}, err
	}

	in.FullName, in.Role, in.PlantID, in.EmployeeID, in.MachineIDs = p.FullName, p.Role, p.PlantID, p.EmployeeID, p.MachineIDs
	endSessions := (cur.Active && !in.Active) || cur.Role != in.Role
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.repo.update(ctx, tx, id, in); err != nil {
			return err
		}
		if err := s.repo.setMachines(ctx, tx, id, in.MachineIDs); err != nil {
			return err
		}
		if endSessions {
			return s.repo.endSessions(ctx, tx, id)
		}
		return nil
	})
	if db.IsUniqueViolation(err) { // employee linked by someone else at the same time
		v := &apperr.ValidationError{}
		v.Add("employee_id", "This employee is already linked to another user.")
		return User{}, v
	}
	if err != nil {
		return User{}, err
	}
	return s.Get(ctx, id)
}

// ResetPassword sets a new password and ends the user's sessions.
func (s *Service) ResetPassword(ctx context.Context, id int64, password string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	if err := auth.ValidatePassword(password); err != nil {
		v := &apperr.ValidationError{}
		v.Add("password", err.Error())
		return v
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.repo.setPassword(ctx, tx, id, hash); err != nil {
			return err
		}
		return s.repo.endSessions(ctx, tx, id)
	})
}
