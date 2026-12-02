package masters

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/middleware"
)

type Service struct {
	pool *pgxpool.Pool
	repo repo
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

var errNoPlant = apperr.New(apperr.ErrForbidden, "Your user has no plant. Ask the admin to set one.")

// scope applies the caller's limits. Admins see everything they ask for.
// Operators only see their own plant, and never inactive rows.
func scope(p *middleware.Principal, f Filter) (Filter, error) {
	if p.IsAdmin() {
		return f, nil
	}
	if p.PlantID == nil {
		return f, errNoPlant
	}
	if f.PlantID != nil && *f.PlantID != *p.PlantID {
		return f, apperr.New(apperr.ErrForbidden, "You can only see your own plant.")
	}
	return Filter{PlantID: p.PlantID}, nil
}

func (s *Service) Plants(ctx context.Context, p *middleware.Principal, f Filter) ([]Plant, error) {
	f, err := scope(p, f)
	if err != nil {
		return nil, err
	}
	return s.repo.plants(ctx, s.pool, f)
}

func (s *Service) Machines(ctx context.Context, p *middleware.Principal, f Filter) ([]Machine, error) {
	f, err := scope(p, f)
	if err != nil {
		return nil, err
	}
	var onlyUser *int64
	if !p.IsAdmin() {
		onlyUser = &p.UserID
	}
	return s.repo.machines(ctx, s.pool, f, onlyUser)
}

func (s *Service) Shifts(ctx context.Context, p *middleware.Principal, f Filter) ([]Shift, error) {
	f, err := scope(p, f)
	if err != nil {
		return nil, err
	}
	return s.repo.shifts(ctx, s.pool, f)
}

func (s *Service) Employees(ctx context.Context, p *middleware.Principal, f Filter) ([]Employee, error) {
	f, err := scope(p, f)
	if err != nil {
		return nil, err
	}
	return s.repo.employees(ctx, s.pool, f)
}

func (s *Service) Lists(ctx context.Context) ([]List, error) {
	return s.repo.lists(ctx, s.pool)
}

func (s *Service) Items(ctx context.Context, p *middleware.Principal, listCode string, f Filter) ([]Item, error) {
	f, err := scope(p, f)
	if err != nil {
		return nil, err
	}
	ok, err := s.repo.listExists(ctx, s.pool, listCode)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.New(apperr.ErrNotFound, "No list with code "+listCode+".")
	}
	return s.repo.items(ctx, s.pool, listCode, f)
}
