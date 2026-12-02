package entries

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logsheet/internal/defs"
	"logsheet/internal/engine"
	"logsheet/internal/masters"
	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/db"
	"logsheet/internal/platform/middleware"
	"logsheet/internal/reports"
)

// Small interfaces on the packages entries uses.
type (
	Loader interface {
		Load(ctx context.Context, versionID int64) (defs.LoadedVersion, error)
	}
	Masters interface {
		Options(ctx context.Context, plantID int64, refs []string) (map[string][]masters.Option, error)
		Machines(ctx context.Context, p *middleware.Principal, f masters.Filter) ([]masters.Machine, error)
		Shifts(ctx context.Context, p *middleware.Principal, f masters.Filter) ([]masters.Shift, error)
	}
	// Recorder copies tagged values into the report tables, inside the entry's transaction.
	Recorder interface {
		Record(ctx context.Context, tx pgx.Tx, src reports.Source) error
		Clear(ctx context.Context, tx pgx.Tx, entryID int64) error
	}
	Passwords interface {
		CheckPassword(ctx context.Context, userID int64, password string) (bool, error)
	}
)

type Service struct {
	pool      *pgxpool.Pool
	repo      repo
	loader    Loader
	masters   Masters
	passwords Passwords
	recorder  Recorder // optional
	tz        *time.Location
	now       func() time.Time
}

// SetRecorder turns on the report tables: submit fills them, reopen and void clear them.
func (s *Service) SetRecorder(r Recorder) { s.recorder = r }

func NewService(pool *pgxpool.Pool, l Loader, m Masters, pw Passwords, tz *time.Location) *Service {
	return &Service{pool: pool, loader: l, masters: m, passwords: pw, tz: tz, now: time.Now}
}

var (
	errEntryNotFound = apperr.New(apperr.ErrNotFound, "Entry not found.")
	errMachine       = apperr.New(apperr.ErrForbidden, "You are not allowed to fill for this machine.")
	errLocked        = apperr.New(apperr.ErrConflict, "This logsheet is submitted and locked.")
	errStale         = apperr.New(apperr.ErrConflict, "Someone else saved this logsheet after you opened it. Reload to see the latest values.")
)

func (s *Service) today() string { return s.now().In(s.tz).Format("2006-01-02") }

// checkMachine refuses unless the operator may fill for the machine. Admins may view any.
func (s *Service) checkMachine(ctx context.Context, p *middleware.Principal, machineID int64) (int64, error) {
	plantID, ok, err := s.repo.machineAllowed(ctx, s.pool, p.UserID, machineID)
	if db.IsNoRows(err) {
		return 0, apperr.New(apperr.ErrNotFound, "Machine not found.")
	}
	if err != nil {
		return 0, err
	}
	if !ok && !p.IsAdmin() {
		return 0, errMachine
	}
	return plantID, nil
}

// Setup returns the operator's machines, the plant's shifts and the shift running now.
func (s *Service) Setup(ctx context.Context, p *middleware.Principal) (Setup, error) {
	ms, err := s.masters.Machines(ctx, p, masters.Filter{})
	if err != nil {
		return Setup{}, err
	}
	sh, err := s.masters.Shifts(ctx, p, masters.Filter{})
	if err != nil {
		return Setup{}, err
	}
	rows := make([]shiftRow, len(sh))
	for i, x := range sh {
		rows[i] = shiftRow{ID: x.ID, PlantID: x.PlantID, Code: x.Code, Name: x.Name, Start: x.StartTime, End: x.EndTime, Active: x.Active}
	}
	cur, date := currentShift(rows, s.now().In(s.tz))
	out := Setup{Machines: ms, Shifts: sh, Current: CurrentShift{Date: date, Today: s.today()}}
	if cur != nil {
		out.Current.ShiftID = &cur.ID
	}
	return out, nil
}

func (s *Service) checkDate(date string) error {
	if _, err := time.Parse("2006-01-02", date); err != nil {
		v := &apperr.ValidationError{}
		v.Add("date", "Use a date like 2026-12-02.")
		return v
	}
	if date > s.today() {
		v := &apperr.ValidationError{}
		v.Add("date", "The date cannot be in the future.")
		return v
	}
	return nil
}

// checkShift refuses a shift that is not an active shift of the plant.
func (s *Service) checkShift(ctx context.Context, plantID, shiftID int64) (shiftRow, error) {
	sh, err := s.repo.shift(ctx, s.pool, shiftID)
	if db.IsNoRows(err) || (err == nil && (sh.PlantID != plantID || !sh.Active)) {
		v := &apperr.ValidationError{}
		v.Add("shift_id", "Choose a shift of the machine's plant.")
		return sh, v
	}
	return sh, err
}

// Today lists the logsheets of a machine for a date and shift, with their entries.
func (s *Service) Today(ctx context.Context, p *middleware.Principal, machineID, shiftID int64, date string) ([]TodayItem, error) {
	plantID, err := s.checkMachine(ctx, p, machineID)
	if err != nil {
		return nil, err
	}
	if err := s.checkDate(date); err != nil {
		return nil, err
	}
	if _, err := s.checkShift(ctx, plantID, shiftID); err != nil {
		return nil, err
	}
	items, err := s.repo.today(ctx, s.pool, machineID, shiftID, date)
	if err != nil {
		return nil, err
	}
	order := map[string]int{"reopened": 0, "draft": 1, "todo": 2, "submitted": 3}
	sort.SliceStable(items, func(i, j int) bool { return order[items[i].Status] < order[items[j].Status] })
	return items, nil
}

// Open returns the live entry for logsheet + machine + date + shift, or creates a draft.
func (s *Service) Open(ctx context.Context, p *middleware.Principal, in OpenInput) (EntryDetail, error) {
	if p.IsAdmin() {
		return EntryDetail{}, apperr.New(apperr.ErrForbidden, "Only operators fill logsheets.")
	}
	plantID, err := s.checkMachine(ctx, p, in.MachineID)
	if err != nil {
		return EntryDetail{}, err
	}
	if err := s.checkDate(in.Date); err != nil {
		return EntryDetail{}, err
	}
	sh, err := s.checkShift(ctx, plantID, in.ShiftID)
	if err != nil {
		return EntryDetail{}, err
	}
	if id, err := s.repo.liveEntryID(ctx, s.pool, in); err == nil {
		return s.Get(ctx, p, id)
	} else if !db.IsNoRows(err) {
		return EntryDetail{}, err
	}

	versionID, err := s.repo.liveVersion(ctx, s.pool, in.LogsheetID, in.MachineID)
	if db.IsNoRows(err) {
		return EntryDetail{}, apperr.New(apperr.ErrNotFound, "This machine has no live version of that logsheet.")
	}
	if err != nil {
		return EntryDetail{}, err
	}
	lv, err := s.loader.Load(ctx, versionID)
	if err != nil {
		return EntryDetail{}, err
	}
	machineCode, err := s.machineCode(ctx, in.MachineID)
	if err != nil {
		return EntryDetail{}, err
	}
	name, err := s.repo.displayName(ctx, s.pool, p.UserID)
	if err != nil {
		return EntryDetail{}, err
	}
	data := engine.Initial(lv.Schema, engine.Context{Date: in.Date, Machine: machineCode, Shift: sh.Code, Operator: name})

	var id int64
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if id, err = s.repo.insertEntry(ctx, tx, in, versionID, data, p.UserID); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, id, "create", p.UserID, []any{}, "")
	})
	if db.IsUniqueViolation(err) {
		// Someone opened it at the same moment: use theirs.
		if id, err := s.repo.liveEntryID(ctx, s.pool, in); err == nil {
			return s.Get(ctx, p, id)
		}
		return EntryDetail{}, apperr.New(apperr.ErrConflict, "This logsheet is already open for this machine, date and shift.")
	}
	if err != nil {
		return EntryDetail{}, err
	}
	return s.Get(ctx, p, id)
}

func (s *Service) machineCode(ctx context.Context, id int64) (string, error) {
	var code string
	err := s.pool.QueryRow(ctx, `SELECT code FROM machines WHERE id = $1`, id).Scan(&code)
	return code, err
}

// load reads an entry and checks that the user may see it.
func (s *Service) load(ctx context.Context, q db.Querier, p *middleware.Principal, id int64, forUpdate bool) (Entry, error) {
	e, err := s.repo.entry(ctx, q, id, forUpdate)
	if db.IsNoRows(err) {
		return Entry{}, errEntryNotFound
	}
	if err != nil {
		return Entry{}, err
	}
	if !p.IsAdmin() {
		if _, err := s.checkMachine(ctx, p, e.MachineID); err != nil {
			if errors.Is(err, apperr.ErrForbidden) {
				return Entry{}, errEntryNotFound
			}
			return Entry{}, err
		}
	}
	return e, nil
}

// engineContext builds the engine context for an entry and a user.
func (s *Service) engineContext(ctx context.Context, e Entry, lv defs.LoadedVersion, userID int64) (engine.Context, map[string][]masters.Option, error) {
	opts, err := s.masters.Options(ctx, e.PlantID, lv.Refs)
	if err != nil {
		return engine.Context{}, nil, err
	}
	lookups := map[string][]string{}
	for ref, list := range opts {
		codes := make([]string, len(list))
		for i, o := range list {
			codes[i] = o.Code
		}
		lookups[ref] = codes
	}
	name, err := s.repo.displayName(ctx, s.pool, userID)
	if err != nil {
		return engine.Context{}, nil, err
	}
	return engine.Context{Date: e.EntryDate, Machine: e.MachineCode, Shift: e.ShiftCode, Operator: name, Lookups: lookups}, opts, nil
}

// Get returns an entry with its forms, lookups and current draft issues.
func (s *Service) Get(ctx context.Context, p *middleware.Principal, id int64) (EntryDetail, error) {
	e, err := s.load(ctx, s.pool, p, id, false)
	if err != nil {
		return EntryDetail{}, err
	}
	lv, err := s.loader.Load(ctx, e.VersionID)
	if err != nil {
		return EntryDetail{}, err
	}
	// The operator name on a submitted entry stays the one saved; for a draft it is the current user.
	ec, opts, err := s.engineContext(ctx, e, lv, p.UserID)
	if err != nil {
		return EntryDetail{}, err
	}
	issues := engine.Validate(lv.Schema, e.Data, ec, engine.ModeDraft)
	if issues == nil {
		issues = []engine.Issue{}
	}
	if e.Data == nil {
		e.Data = engine.Data{}
	}
	return EntryDetail{Entry: e, Forms: lv.Forms, Lookups: opts, Context: ec, Issues: issues}, nil
}

// Save stores a draft. The data is cleaned and computed by the engine; issues are returned, not blocking.
func (s *Service) Save(ctx context.Context, p *middleware.Principal, id int64, in SaveInput) (SaveResult, error) {
	var res SaveResult
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		e, err := s.load(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if e.Status != "draft" {
			return errLocked
		}
		if in.LockVersion != e.LockVersion {
			return errStale
		}
		lv, err := s.loader.Load(ctx, e.VersionID)
		if err != nil {
			return err
		}
		ec, _, err := s.engineContext(ctx, e, lv, p.UserID)
		if err != nil {
			return err
		}
		data := engine.Compute(lv.Schema, engine.Strip(lv.Schema, in.Data), ec)
		changes := diff(e.Data, data)
		lockV, at, err := s.repo.saveData(ctx, tx, id, data, p.UserID)
		if err != nil {
			return err
		}
		if len(changes) > 0 {
			if err := s.repo.log(ctx, tx, id, "save", p.UserID, changes, ""); err != nil {
				return err
			}
		}
		issues := engine.Validate(lv.Schema, data, ec, engine.ModeDraft)
		if issues == nil {
			issues = []engine.Issue{}
		}
		res = SaveResult{Data: data, LockVersion: lockV, Issues: issues, UpdatedAt: at}
		return nil
	})
	return res, err
}

// Submit checks the password and every rule, fills signatures, and locks the entry.
func (s *Service) Submit(ctx context.Context, p *middleware.Principal, id int64, in SubmitInput) (EntryDetail, error) {
	ok, err := s.passwords.CheckPassword(ctx, p.UserID, in.Password)
	if err != nil {
		return EntryDetail{}, err
	}
	if !ok {
		v := &apperr.ValidationError{}
		v.Add("password", "Wrong password.")
		return EntryDetail{}, v
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		e, err := s.load(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if e.Status != "draft" {
			return errLocked
		}
		if in.LockVersion != e.LockVersion {
			return errStale
		}
		lv, err := s.loader.Load(ctx, e.VersionID)
		if err != nil {
			return err
		}
		ec, _, err := s.engineContext(ctx, e, lv, p.UserID)
		if err != nil {
			return err
		}
		ec.Signature = map[string]any{"name": ec.Operator, "at": s.now().In(s.tz).Format(time.RFC3339)}
		data := engine.Compute(lv.Schema, engine.Strip(lv.Schema, in.Data), ec)
		if issues := engine.Validate(lv.Schema, data, ec, engine.ModeSubmit); len(issues) > 0 {
			return defs.IssuesError(issues)
		}
		changes := diff(e.Data, data)
		if _, _, err := s.repo.saveData(ctx, tx, id, data, p.UserID); err != nil {
			return err
		}
		if err := s.repo.markSubmitted(ctx, tx, id, p.UserID); err != nil {
			return err
		}
		if s.recorder != nil {
			err := s.recorder.Record(ctx, tx, reports.Source{
				EntryID: id, LogsheetID: e.LogsheetID, PlantID: e.PlantID, MachineID: e.MachineID, ShiftID: e.ShiftID,
				Date: e.EntryDate, Operator: ec.Operator, Schema: lv.Schema, Data: data,
			})
			if err != nil {
				return err
			}
		}
		return s.repo.log(ctx, tx, id, "submit", p.UserID, changes, "")
	})
	if err != nil {
		return EntryDetail{}, err
	}
	return s.Get(ctx, p, id)
}

// History lists the user's entries of the last `days` days.
func (s *Service) History(ctx context.Context, p *middleware.Principal, days int) ([]HistoryItem, error) {
	if days <= 0 || days > 31 {
		days = 7
	}
	since := s.now().In(s.tz).AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	return s.repo.history(ctx, s.pool, p.UserID, since)
}

// ---------- change log helpers ----------

type change struct {
	Path string `json:"path"`
	Old  any    `json:"old"`
	New  any    `json:"new"`
}

const maxChanges = 200

// diff lists the values that changed between two data trees (totals are skipped).
func diff(old, new engine.Data) []change {
	a, b := map[string]any{}, map[string]any{}
	flatten("", map[string]any(old), a)
	flatten("", map[string]any(new), b)
	var out []change
	for k, nv := range b {
		if ov, ok := a[k]; !ok || !reflect.DeepEqual(ov, nv) {
			if !(ov == nil && nv == nil) {
				out = append(out, change{Path: k, Old: a[k], New: nv})
			}
		}
	}
	for k, ov := range a {
		if _, ok := b[k]; !ok && ov != nil {
			out = append(out, change{Path: k, Old: ov, New: nil})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	if len(out) > maxChanges {
		out = append(out[:maxChanges], change{Path: fmt.Sprintf("(+%d more)", len(out)-maxChanges)})
	}
	return out
}

func flatten(prefix string, v any, out map[string]any) {
	switch t := v.(type) {
	case map[string]any:
		if _, isSig := t["at"]; isSig && len(t) == 2 { // a signature value
			out[prefix] = t
			return
		}
		for k, x := range t {
			if k == "totals" {
				continue
			}
			flatten(join(prefix, k), x, out)
		}
	case []any:
		for i, x := range t {
			flatten(join(prefix, strconv.Itoa(i)), x, out)
		}
	default:
		out[prefix] = v
	}
}

func join(a, b string) string {
	if a == "" {
		return b
	}
	return a + "." + b
}
