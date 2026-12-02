package entries

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/db"
	"logsheet/internal/platform/middleware"
)

// Admin side of entries: search, change log, reopen, void.

const maxPage = 200

func validDay(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// Search lists entries for the admin, newest first.
func (s *Service) Search(ctx context.Context, f SearchFilter) (SearchResult, error) {
	v := &apperr.ValidationError{}
	if !validDay(f.DateFrom) {
		v.Add("date_from", "Use a date like 2026-12-02.")
	}
	if !validDay(f.DateTo) {
		v.Add("date_to", "Use a date like 2026-12-02.")
	}
	switch f.Status {
	case "", "draft", "reopened", "submitted", "void":
	default:
		v.Add("status", "Choose draft, reopened, submitted or void.")
	}
	if err := v.OrNil(); err != nil {
		return SearchResult{}, err
	}
	if f.Limit <= 0 || f.Limit > maxPage {
		f.Limit = 50
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	return s.repo.search(ctx, s.pool, f)
}

// Log returns the change log of an entry, newest first.
func (s *Service) Log(ctx context.Context, p *middleware.Principal, id int64) ([]LogItem, error) {
	if _, err := s.load(ctx, s.pool, p, id, false); err != nil {
		return nil, err
	}
	return s.repo.logItems(ctx, s.pool, id)
}

func cleanReason(r string) (string, error) {
	r = strings.TrimSpace(r)
	v := &apperr.ValidationError{}
	switch {
	case r == "":
		v.Add("reason", "Enter a reason.")
	case utf8.RuneCountInString(r) > 500:
		v.Add("reason", "Use at most 500 characters.")
	default:
		return r, nil
	}
	return "", v
}

// Reopen sends a submitted entry back to draft. The operator sees the reason. Admin only.
func (s *Service) Reopen(ctx context.Context, p *middleware.Principal, id int64, in ReasonInput) (EntryDetail, error) {
	reason, err := cleanReason(in.Reason)
	if err != nil {
		return EntryDetail{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		e, err := s.load(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if e.Status != "submitted" {
			return apperr.New(apperr.ErrConflict, "Only a submitted entry can be reopened.")
		}
		if err := s.repo.reopen(ctx, tx, id, reason, p.UserID); err != nil {
			return err
		}
		if err := s.clearReports(ctx, tx, id); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, id, "reopen", p.UserID, []any{}, reason)
	})
	if err != nil {
		return EntryDetail{}, err
	}
	return s.Get(ctx, p, id)
}

// Void marks a wrong entry (for example a duplicate) as void. It frees the
// logsheet + machine + date + shift slot. Nothing is deleted. Admin only.
func (s *Service) Void(ctx context.Context, p *middleware.Principal, id int64, in ReasonInput) (EntryDetail, error) {
	reason, err := cleanReason(in.Reason)
	if err != nil {
		return EntryDetail{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		e, err := s.load(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if e.Status == "void" {
			return apperr.New(apperr.ErrConflict, "This entry is already void.")
		}
		if err := s.repo.void(ctx, tx, id, reason, p.UserID); err != nil {
			return err
		}
		if err := s.clearReports(ctx, tx, id); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, id, "void", p.UserID, []any{}, reason)
	})
	if err != nil {
		return EntryDetail{}, err
	}
	return s.Get(ctx, p, id)
}

func (s *Service) clearReports(ctx context.Context, tx pgx.Tx, id int64) error {
	if s.recorder == nil {
		return nil
	}
	return s.recorder.Clear(ctx, tx, id)
}
