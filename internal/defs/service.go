package defs

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logsheet/internal/engine"
	"logsheet/internal/masters"
	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/db"
	"logsheet/internal/platform/middleware"
)

// Masters is what defs needs from the masters package.
type Masters interface {
	Options(ctx context.Context, plantID int64, refs []string) (map[string][]masters.Option, error)
	ListExists(ctx context.Context, code string) (bool, error)
}

type Service struct {
	pool    *pgxpool.Pool
	repo    repo
	masters Masters
}

func NewService(pool *pgxpool.Pool, m Masters) *Service { return &Service{pool: pool, masters: m} }

var (
	errLogsheetNotFound = apperr.New(apperr.ErrNotFound, "Logsheet not found.")
	errVersionNotFound  = apperr.New(apperr.ErrNotFound, "Version not found.")
	errFormNotFound     = apperr.New(apperr.ErrNotFound, "Form not found.")
	errFieldNotFound    = apperr.New(apperr.ErrNotFound, "Field not found.")
	errNotDraft         = apperr.New(apperr.ErrConflict, "Only a draft version can change. Start a new revision first.")
	logsheetCodeRe      = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,29}$`)
)

func uid(p *middleware.Principal) int64 {
	if p == nil {
		return 0
	}
	return p.UserID
}

// ---------- logsheets ----------

func (s *Service) List(ctx context.Context, f ListFilter) ([]Logsheet, error) {
	f.Search = strings.TrimSpace(f.Search)
	return s.repo.listLogsheets(ctx, s.pool, f)
}

func (s *Service) Get(ctx context.Context, id int64) (LogsheetDetail, error) {
	l, err := s.repo.logsheet(ctx, s.pool, id)
	if db.IsNoRows(err) {
		return LogsheetDetail{}, errLogsheetNotFound
	}
	if err != nil {
		return LogsheetDetail{}, err
	}
	vs, err := s.repo.versions(ctx, s.pool, id)
	if err != nil {
		return LogsheetDetail{}, err
	}
	ids, err := s.repo.machineIDs(ctx, s.pool, id)
	if err != nil {
		return LogsheetDetail{}, err
	}
	return LogsheetDetail{Logsheet: l, Versions: vs, MachineIDs: ids}, nil
}

func cleanLogsheet(in *LogsheetInput) *apperr.ValidationError {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	in.Process = strings.TrimSpace(in.Process)
	in.DocNo = strings.TrimSpace(in.DocNo)
	if in.Frequency == "" {
		in.Frequency = "shift"
	}
	v := &apperr.ValidationError{}
	if in.Name == "" {
		v.Add("name", "Enter a name.")
	} else if len(in.Name) > 100 {
		v.Add("name", "Use at most 100 characters.")
	}
	if len(in.Process) > 60 {
		v.Add("process", "Use at most 60 characters.")
	}
	if len(in.DocNo) > 60 {
		v.Add("doc_no", "Use at most 60 characters.")
	}
	if in.Frequency != "shift" && in.Frequency != "day" {
		v.Add("frequency", "Choose per shift or per day.")
	}
	return v
}

// Create adds a logsheet and its first draft (Rev 1).
func (s *Service) Create(ctx context.Context, p *middleware.Principal, in LogsheetInput) (LogsheetDetail, error) {
	v := cleanLogsheet(&in)
	if !logsheetCodeRe.MatchString(in.Code) {
		v.Add("code", "Use 2–30 capital letters, digits, - or _, for example LDC-RBD.")
	}
	if in.PlantID == 0 {
		v.Add("plant_id", "Choose a plant.")
	} else if ok, err := s.repo.plantActive(ctx, s.pool, in.PlantID); err != nil {
		return LogsheetDetail{}, err
	} else if !ok {
		v.Add("plant_id", "This plant does not exist or is inactive.")
	}
	if err := v.OrNil(); err != nil {
		return LogsheetDetail{}, err
	}
	var id int64
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if id, err = s.repo.insertLogsheet(ctx, tx, in); err != nil {
			return err
		}
		vid, err := s.repo.insertVersion(ctx, tx, id, 1, nil, uid(p))
		if err != nil {
			return err
		}
		return s.repo.log(ctx, tx, id, &vid, "create", map[string]any{"code": in.Code}, uid(p))
	})
	if db.IsUniqueViolation(err) {
		v := &apperr.ValidationError{}
		v.Add("code", "A logsheet with this code already exists.")
		return LogsheetDetail{}, v
	}
	if err != nil {
		return LogsheetDetail{}, err
	}
	return s.Get(ctx, id)
}

// Update edits the logsheet details. Code and plant do not change.
func (s *Service) Update(ctx context.Context, p *middleware.Principal, id int64, in LogsheetInput) (LogsheetDetail, error) {
	cur, err := s.Get(ctx, id)
	if err != nil {
		return LogsheetDetail{}, err
	}
	if err := cleanLogsheet(&in).OrNil(); err != nil {
		return LogsheetDetail{}, err
	}
	active := cur.Active
	if in.Active != nil {
		active = *in.Active
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.repo.updateLogsheet(ctx, tx, id, in, active); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, id, nil, "update", in, uid(p))
	})
	if err != nil {
		return LogsheetDetail{}, err
	}
	return s.Get(ctx, id)
}

// SetMachines sets which machines use the logsheet. They must be machines of its plant.
func (s *Service) SetMachines(ctx context.Context, p *middleware.Principal, id int64, ids []int64) (LogsheetDetail, error) {
	cur, err := s.Get(ctx, id)
	if err != nil {
		return LogsheetDetail{}, err
	}
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	if len(ids) > 0 {
		n, err := s.repo.machinesInPlant(ctx, s.pool, cur.PlantID, ids)
		if err != nil {
			return LogsheetDetail{}, err
		}
		if n != len(ids) {
			v := &apperr.ValidationError{}
			v.Add("machine_ids", "Every machine must be an active machine of the logsheet's plant.")
			return LogsheetDetail{}, v
		}
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.repo.setMachines(ctx, tx, id, ids); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, id, nil, "machines", map[string]any{"machine_ids": ids}, uid(p))
	})
	if err != nil {
		return LogsheetDetail{}, err
	}
	return s.Get(ctx, id)
}

// NewRevision starts a new draft as a copy of fromVersionID (a version of the same logsheet).
func (s *Service) NewRevision(ctx context.Context, p *middleware.Principal, logsheetID, fromVersionID int64) (Version, error) {
	cur, err := s.Get(ctx, logsheetID)
	if err != nil {
		return Version{}, err
	}
	if cur.DraftVersionID != nil {
		return Version{}, apperr.New(apperr.ErrConflict, fmt.Sprintf("Rev %d is already a draft. Edit that one.", *cur.DraftRev))
	}
	var from *Version
	for i := range cur.Versions {
		if cur.Versions[i].ID == fromVersionID {
			from = &cur.Versions[i]
		}
	}
	if from == nil {
		return Version{}, errVersionNotFound
	}
	var newID int64
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		rev, err := s.repo.maxRev(ctx, tx, logsheetID)
		if err != nil {
			return err
		}
		if newID, err = s.repo.insertVersion(ctx, tx, logsheetID, rev+1, &from.Rev, uid(p)); err != nil {
			return err
		}
		if err := s.repo.copyVersion(ctx, tx, from.ID, newID); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, logsheetID, &newID, "new_revision", map[string]any{"rev": rev + 1, "from_rev": from.Rev}, uid(p))
	})
	if db.IsUniqueViolation(err) {
		return Version{}, apperr.New(apperr.ErrConflict, "This logsheet already has a draft.")
	}
	if err != nil {
		return Version{}, err
	}
	return s.repo.version(ctx, s.pool, newID)
}

// ---------- versions ----------

// Version returns a version with its forms, fields and lookup choices.
func (s *Service) Version(ctx context.Context, id int64) (VersionDetail, error) {
	v, err := s.repo.version(ctx, s.pool, id)
	if db.IsNoRows(err) {
		return VersionDetail{}, errVersionNotFound
	}
	if err != nil {
		return VersionDetail{}, err
	}
	l, err := s.repo.logsheet(ctx, s.pool, v.LogsheetID)
	if err != nil {
		return VersionDetail{}, err
	}
	forms, err := s.repo.forms(ctx, s.pool, id)
	if err != nil {
		return VersionDetail{}, err
	}
	lookups, err := s.masters.Options(ctx, l.PlantID, lookupRefs(forms))
	if err != nil {
		return VersionDetail{}, err
	}
	return VersionDetail{Version: v, Logsheet: l, Forms: forms, Lookups: lookups}, nil
}

// lookupRefs lists the master refs used by lookup fields (plus shifts and machines, always handy).
func lookupRefs(forms []FormDef) []string {
	refs := []string{"machines", "shifts"}
	for _, f := range forms {
		for _, fd := range f.Fields {
			if fd.Type == engine.TypeLookup && fd.MasterRef != "" && !slices.Contains(refs, fd.MasterRef) {
				refs = append(refs, fd.MasterRef)
			}
		}
	}
	return refs
}

// Check runs the publish checks without publishing.
func (s *Service) Check(ctx context.Context, id int64) ([]engine.Issue, error) {
	if _, err := s.repo.version(ctx, s.pool, id); db.IsNoRows(err) {
		return nil, errVersionNotFound
	} else if err != nil {
		return nil, err
	}
	forms, err := s.repo.forms(ctx, s.pool, id)
	if err != nil {
		return nil, err
	}
	return s.check(ctx, forms)
}

func (s *Service) check(ctx context.Context, forms []FormDef) ([]engine.Issue, error) {
	var lookupErr error
	issues := engine.CheckSchema(Schema(forms), func(code string) bool {
		ok, err := s.masters.ListExists(ctx, code)
		if err != nil {
			lookupErr = err
		}
		return ok
	})
	if issues == nil {
		issues = []engine.Issue{}
	}
	return issues, lookupErr
}

// IssuesError turns engine issues into a validation error (HTTP 422).
// Each issue's path (e.g. F02.weight) becomes the error's field.
func IssuesError(issues []engine.Issue) error {
	v := &apperr.ValidationError{}
	for _, is := range issues {
		v.Add(is.Path, is.Message)
	}
	return v
}

// Publish checks the draft and makes it the live version. The old live version is retired.
func (s *Service) Publish(ctx context.Context, p *middleware.Principal, id int64) (VersionDetail, error) {
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		logsheetID, status, err := s.repo.lockVersion(ctx, tx, id)
		if db.IsNoRows(err) {
			return errVersionNotFound
		}
		if err != nil {
			return err
		}
		if status != "draft" {
			return errNotDraft
		}
		forms, err := s.repo.forms(ctx, tx, id)
		if err != nil {
			return err
		}
		issues, err := s.check(ctx, forms)
		if err != nil {
			return err
		}
		if len(issues) > 0 {
			return IssuesError(issues)
		}
		if err := s.repo.publish(ctx, tx, logsheetID, id, uid(p)); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, logsheetID, &id, "publish", nil, uid(p))
	})
	if err != nil {
		return VersionDetail{}, err
	}
	return s.Version(ctx, id)
}

// inDraft locks the version and refuses unless it is a draft. It returns the logsheet id.
func (s *Service) inDraft(ctx context.Context, tx pgx.Tx, versionID int64) (int64, error) {
	logsheetID, status, err := s.repo.lockVersion(ctx, tx, versionID)
	if db.IsNoRows(err) {
		return 0, errVersionNotFound
	}
	if err != nil {
		return 0, err
	}
	if status != "draft" {
		return 0, errNotDraft
	}
	return logsheetID, nil
}

// ---------- forms ----------

func rowKeyFromLabel(label string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(label)) {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "_") {
				b.WriteRune('_')
			}
		}
	}
	k := strings.Trim(b.String(), "_")
	if len(k) > 40 {
		k = k[:40]
	}
	return k
}

func cleanForm(in *FormInput) *apperr.ValidationError {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	v := &apperr.ValidationError{}
	if in.Code != "" && !engine.ValidFormCode(in.Code) {
		v.Add("code", "Start with a letter; use letters, digits or _ (at most 20).")
	}
	if in.Name == "" {
		v.Add("name", "Enter a name.")
	} else if len(in.Name) > 100 {
		v.Add("name", "Use at most 100 characters.")
	}
	if !engine.ValidLayout(in.Layout) {
		v.Add("layout", "Choose a layout.")
	}
	if in.MinRows < 0 || in.MinRows > 50 {
		v.Add("min_rows", "Use a number from 0 to 50.")
	}
	rows := make([]engine.MatrixRow, 0, len(in.MatrixRows))
	seen := map[string]bool{}
	for _, r := range in.MatrixRows {
		r.Label = strings.TrimSpace(r.Label)
		r.Key = strings.TrimSpace(r.Key)
		if r.Label == "" && r.Key == "" {
			continue
		}
		if r.Key == "" {
			r.Key = rowKeyFromLabel(r.Label)
		}
		if r.Label == "" || !engine.ValidRowKey(r.Key) {
			v.Add("matrix_rows", "Every row needs a label and a key of letters, digits or _.")
			break
		}
		if seen[r.Key] {
			v.Add("matrix_rows", "Two rows have the key "+r.Key+".")
			break
		}
		seen[r.Key] = true
		rows = append(rows, r)
	}
	if in.Layout != engine.LayoutMatrix && in.Layout != engine.LayoutMatrixHeader {
		rows = []engine.MatrixRow{}
	}
	if in.Layout != engine.LayoutTable && in.Layout != engine.LayoutHeaderTable {
		in.MinRows = 0
	}
	in.MatrixRows = rows
	return v
}

func nextFormCode(codes []string) string {
	for i := len(codes) + 1; ; i++ {
		c := fmt.Sprintf("F%02d", i)
		if !slices.ContainsFunc(codes, func(x string) bool { return strings.EqualFold(x, c) }) {
			return c
		}
	}
}

func formCodeTaken() error {
	v := &apperr.ValidationError{}
	v.Add("code", "Another form in this version has this code.")
	return v
}

func (s *Service) CreateForm(ctx context.Context, p *middleware.Principal, versionID int64, in FormInput) (FormDef, error) {
	if err := cleanForm(&in).OrNil(); err != nil {
		return FormDef{}, err
	}
	var id int64
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		logsheetID, err := s.inDraft(ctx, tx, versionID)
		if err != nil {
			return err
		}
		if in.Code == "" {
			codes, err := s.repo.formCodes(ctx, tx, versionID)
			if err != nil {
				return err
			}
			in.Code = nextFormCode(codes)
		}
		if id, err = s.repo.insertForm(ctx, tx, versionID, in); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, logsheetID, &versionID, "form_add", in, uid(p))
	})
	if db.IsUniqueViolation(err) {
		return FormDef{}, formCodeTaken()
	}
	if err != nil {
		return FormDef{}, err
	}
	return s.form(ctx, versionID, id)
}

func (s *Service) form(ctx context.Context, versionID, formID int64) (FormDef, error) {
	forms, err := s.repo.forms(ctx, s.pool, versionID)
	if err != nil {
		return FormDef{}, err
	}
	for _, f := range forms {
		if f.ID == formID {
			return f, nil
		}
	}
	return FormDef{}, errFormNotFound
}

func (s *Service) UpdateForm(ctx context.Context, p *middleware.Principal, formID int64, in FormInput) (FormDef, error) {
	versionID, err := s.repo.formVersion(ctx, s.pool, formID)
	if db.IsNoRows(err) {
		return FormDef{}, errFormNotFound
	}
	if err != nil {
		return FormDef{}, err
	}
	v := cleanForm(&in)
	if in.Code == "" {
		v.Add("code", "Enter a code, for example F01.")
	}
	if err := v.OrNil(); err != nil {
		return FormDef{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		logsheetID, err := s.inDraft(ctx, tx, versionID)
		if err != nil {
			return err
		}
		if err := s.repo.updateForm(ctx, tx, formID, in); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, logsheetID, &versionID, "form_edit", map[string]any{"form_id": formID, "form": in}, uid(p))
	})
	if db.IsUniqueViolation(err) {
		return FormDef{}, formCodeTaken()
	}
	if err != nil {
		return FormDef{}, err
	}
	return s.form(ctx, versionID, formID)
}

func (s *Service) DeleteForm(ctx context.Context, p *middleware.Principal, formID int64) error {
	versionID, err := s.repo.formVersion(ctx, s.pool, formID)
	if db.IsNoRows(err) {
		return errFormNotFound
	}
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		logsheetID, err := s.inDraft(ctx, tx, versionID)
		if err != nil {
			return err
		}
		if err := s.repo.deleteForm(ctx, tx, formID); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, logsheetID, &versionID, "form_remove", map[string]any{"form_id": formID}, uid(p))
	})
}

// ReorderForms sets the form order. ids must be every form of the version.
func (s *Service) ReorderForms(ctx context.Context, p *middleware.Principal, versionID int64, ids []int64) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		logsheetID, err := s.inDraft(ctx, tx, versionID)
		if err != nil {
			return err
		}
		total, err := s.repo.countForms(ctx, tx, versionID)
		if err != nil {
			return err
		}
		n, err := s.repo.reorderForms(ctx, tx, versionID, ids)
		if err != nil {
			return err
		}
		if n != total || int64(len(ids)) != total {
			v := &apperr.ValidationError{}
			v.Add("form_ids", "Send every form of this version once.")
			return v
		}
		return s.repo.log(ctx, tx, logsheetID, &versionID, "form_order", map[string]any{"form_ids": ids}, uid(p))
	})
}

// ---------- fields ----------

func isNumeric(t string) bool {
	return t == engine.TypeNumber || t == engine.TypeCalc || t == engine.TypeDuration
}

// cleanField trims the input, drops settings that do not fit the type, and checks the rest.
// layout is the layout of the field's form.
func cleanField(in *FieldInput, layout string) *apperr.ValidationError {
	in.Key = strings.TrimSpace(in.Key)
	in.Label = strings.TrimSpace(in.Label)
	in.Section = strings.TrimSpace(in.Section)
	in.Unit = strings.TrimSpace(in.Unit)
	in.MasterRef = strings.TrimSpace(in.MasterRef)
	in.Default = strings.TrimSpace(in.Default)
	in.Formula = strings.TrimSpace(in.Formula)
	in.ReportTag = strings.TrimSpace(in.ReportTag)
	parts := engine.PartsFor(layout)
	if in.Part == "" && len(parts) > 0 {
		in.Part = parts[len(parts)-1]
	}

	v := &apperr.ValidationError{}
	if !engine.ValidFieldKey(in.Key) {
		v.Add("key", "Start with a small letter; use small letters, digits or _ (not a reserved word).")
	}
	if !engine.ValidReportTag(in.ReportTag) {
		v.Add("report_tag", "Unknown report tag.")
	}
	if in.Label == "" {
		v.Add("label", "Enter a label.")
	} else if len(in.Label) > 100 {
		v.Add("label", "Use at most 100 characters.")
	}
	if !engine.ValidType(in.Type) {
		v.Add("type", "Choose a type.")
		return v
	}
	if !slices.Contains(parts, in.Part) {
		v.Add("part", "This form's layout has no "+in.Part+" part.")
	}

	// Keep only the settings that make sense for the type.
	if !isNumeric(in.Type) {
		in.Min, in.Max, in.ShowTotal = nil, nil, false
	}
	if in.Type != engine.TypeDropdown {
		in.Options = []string{}
	}
	if in.Type != engine.TypeLookup {
		in.MasterRef = ""
	}
	if in.Type != engine.TypeCalc && in.Type != engine.TypeDuration {
		in.Formula = ""
	}
	if in.Part == engine.PartHeader {
		in.ShowTotal = false
	} else {
		in.AutoFill = ""
	}
	if in.Options == nil {
		in.Options = []string{}
	}

	if in.Min != nil && in.Max != nil && *in.Min > *in.Max {
		v.Add("max", "Max must not be less than min.")
	}
	if in.Type == engine.TypeDropdown {
		var opts []string
		for _, o := range in.Options {
			o = strings.TrimSpace(o)
			if o != "" && !slices.Contains(opts, o) {
				opts = append(opts, o)
			}
		}
		in.Options = opts
		if len(opts) == 0 {
			v.Add("options", "Enter at least one option.")
		}
	}
	if in.Type == engine.TypeLookup {
		ok := in.MasterRef == "machines" || in.MasterRef == "shifts" || in.MasterRef == "employees" ||
			(strings.HasPrefix(in.MasterRef, "list:") && len(in.MasterRef) > 5)
		if !ok {
			v.Add("master_ref", "Choose machines, shifts, employees or a list.")
		}
	}
	if in.Type == engine.TypeCalc || in.Type == engine.TypeDuration {
		if in.Formula == "" {
			v.Add("formula", "Enter a formula, for example duration(from, to).")
		} else if _, err := engine.ParseFormula(in.Formula); err != nil {
			v.Add("formula", err.Error())
		}
	}
	switch in.AutoFill {
	case "", engine.AutoMachine, engine.AutoShift, engine.AutoDate, engine.AutoOperator:
	default:
		v.Add("auto_fill", "Unknown app value.")
	}
	if in.Type == engine.TypeAutoNumber && in.Part != engine.PartTable {
		v.Add("type", "An auto number only works in a table.")
	}
	if in.Computed() {
		in.Required = false
		in.ReadOnly = true
	}
	return v
}

func fieldKeyTaken() error {
	v := &apperr.ValidationError{}
	v.Add("key", "Another field in this form has this key.")
	return v
}

func (s *Service) CreateField(ctx context.Context, p *middleware.Principal, formID int64, in FieldInput) (FieldDef, error) {
	versionID, err := s.repo.formVersion(ctx, s.pool, formID)
	if db.IsNoRows(err) {
		return FieldDef{}, errFormNotFound
	}
	if err != nil {
		return FieldDef{}, err
	}
	layout, err := s.repo.formLayout(ctx, s.pool, formID)
	if err != nil {
		return FieldDef{}, err
	}
	if err := cleanField(&in, layout).OrNil(); err != nil {
		return FieldDef{}, err
	}
	var id int64
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		logsheetID, err := s.inDraft(ctx, tx, versionID)
		if err != nil {
			return err
		}
		if id, err = s.repo.insertField(ctx, tx, formID, in); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, logsheetID, &versionID, "field_add", map[string]any{"form_id": formID, "field": in}, uid(p))
	})
	if db.IsUniqueViolation(err) {
		return FieldDef{}, fieldKeyTaken()
	}
	if err != nil {
		return FieldDef{}, err
	}
	return s.repo.field(ctx, s.pool, id)
}

func (s *Service) UpdateField(ctx context.Context, p *middleware.Principal, fieldID int64, in FieldInput) (FieldDef, error) {
	formID, versionID, err := s.repo.fieldForm(ctx, s.pool, fieldID)
	if db.IsNoRows(err) {
		return FieldDef{}, errFieldNotFound
	}
	if err != nil {
		return FieldDef{}, err
	}
	layout, err := s.repo.formLayout(ctx, s.pool, formID)
	if err != nil {
		return FieldDef{}, err
	}
	if err := cleanField(&in, layout).OrNil(); err != nil {
		return FieldDef{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		logsheetID, err := s.inDraft(ctx, tx, versionID)
		if err != nil {
			return err
		}
		if err := s.repo.updateField(ctx, tx, fieldID, in); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, logsheetID, &versionID, "field_edit", map[string]any{"field_id": fieldID, "field": in}, uid(p))
	})
	if db.IsUniqueViolation(err) {
		return FieldDef{}, fieldKeyTaken()
	}
	if err != nil {
		return FieldDef{}, err
	}
	return s.repo.field(ctx, s.pool, fieldID)
}

func (s *Service) DeleteField(ctx context.Context, p *middleware.Principal, fieldID int64) error {
	_, versionID, err := s.repo.fieldForm(ctx, s.pool, fieldID)
	if db.IsNoRows(err) {
		return errFieldNotFound
	}
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		logsheetID, err := s.inDraft(ctx, tx, versionID)
		if err != nil {
			return err
		}
		if err := s.repo.deleteField(ctx, tx, fieldID); err != nil {
			return err
		}
		return s.repo.log(ctx, tx, logsheetID, &versionID, "field_remove", map[string]any{"field_id": fieldID}, uid(p))
	})
}

// ReorderFields sets the field order of a form. ids must be every field of the form.
func (s *Service) ReorderFields(ctx context.Context, p *middleware.Principal, formID int64, ids []int64) error {
	versionID, err := s.repo.formVersion(ctx, s.pool, formID)
	if db.IsNoRows(err) {
		return errFormNotFound
	}
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		logsheetID, err := s.inDraft(ctx, tx, versionID)
		if err != nil {
			return err
		}
		total, err := s.repo.countFields(ctx, tx, formID)
		if err != nil {
			return err
		}
		n, err := s.repo.reorderFields(ctx, tx, formID, ids)
		if err != nil {
			return err
		}
		if n != total || int64(len(ids)) != total {
			v := &apperr.ValidationError{}
			v.Add("field_ids", "Send every field of this form once.")
			return v
		}
		return s.repo.log(ctx, tx, logsheetID, &versionID, "field_order", map[string]any{"form_id": formID, "field_ids": ids}, uid(p))
	})
}
