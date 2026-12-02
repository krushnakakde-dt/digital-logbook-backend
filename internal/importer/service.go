package importer

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"logsheet/internal/defs"
	"logsheet/internal/masters"
	"logsheet/internal/platform/apperr"
	"logsheet/internal/platform/middleware"
)

// Defs is what the importer needs from the defs package.
type Defs interface {
	List(ctx context.Context, f defs.ListFilter) ([]defs.Logsheet, error)
	Create(ctx context.Context, p *middleware.Principal, in defs.LogsheetInput) (defs.LogsheetDetail, error)
	Version(ctx context.Context, id int64) (defs.VersionDetail, error)
	CreateForm(ctx context.Context, p *middleware.Principal, versionID int64, in defs.FormInput) (defs.FormDef, error)
	CreateField(ctx context.Context, p *middleware.Principal, formID int64, in defs.FieldInput) (defs.FieldDef, error)
}

// Masters is what the importer needs from the masters package.
type Masters interface {
	Plants(ctx context.Context, p *middleware.Principal, f masters.Filter) ([]masters.Plant, error)
	ListExists(ctx context.Context, code string) (bool, error)
}

type Service struct {
	defs    Defs
	masters Masters
}

func NewService(d Defs, m Masters) *Service { return &Service{defs: d, masters: m} }

// LogsheetSummary is one logsheet of the file, as it would be imported.
type LogsheetSummary struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Forms   int    `json:"forms"`
	Fields  int    `json:"fields"`
	Errors  int    `json:"errors"`
	Exists  bool   `json:"exists"`
	Action  string `json:"action"` // create | add_to_draft | skip
	Message string `json:"message"`
}

// Summary counts the check table.
type Summary struct {
	Rows     int `json:"rows"`
	OK       int `json:"ok"`
	Warnings int `json:"warnings"`
	Errors   int `json:"errors"`
}

// Preview is the check table. Nothing is saved.
type Preview struct {
	Plant     string            `json:"plant"`
	Plants    []string          `json:"plants"`
	Summary   Summary           `json:"summary"`
	Logsheets []LogsheetSummary `json:"logsheets"`
	Rows      []CheckRow        `json:"rows"`
}

// ApplyResult is what happened to one logsheet.
type ApplyResult struct {
	Code    string   `json:"code"`
	Status  string   `json:"status"` // created | updated | skipped
	Forms   int      `json:"forms"`
	Fields  int      `json:"fields"`
	Message string   `json:"message"`
	Problem []string `json:"problems"`
}

// Result is the answer of Apply.
type Result struct {
	Plant     string        `json:"plant"`
	Logsheets []ApplyResult `json:"logsheets"`
}

func (s *Service) lists(ctx context.Context) (listChecker, error) {
	have := map[string]bool{}
	for _, ref := range masterRefs {
		if code, ok := strings.CutPrefix(ref, "list:"); ok {
			okList, err := s.masters.ListExists(ctx, code)
			if err != nil {
				return nil, err
			}
			have[code] = okList
		}
	}
	return func(code string) bool { return have[code] }, nil
}

func (s *Service) plan(ctx context.Context, data []byte, plant string) (*workbook, string, *plan, error) {
	wb, err := parse(data)
	if err != nil {
		return nil, "", nil, err
	}
	plant = strings.TrimSpace(plant)
	if plant == "" {
		plant = wb.PlantOrder[0]
	}
	if !slices.Contains(wb.PlantOrder, plant) {
		v := &apperr.ValidationError{}
		v.Add("plant", "The file has no rows for the plant "+plant+".")
		return nil, "", nil, v
	}
	lists, err := s.lists(ctx)
	if err != nil {
		return nil, "", nil, err
	}
	return wb, plant, build(wb, plant, lists), nil
}

func countFields(l *planLogsheet) (forms, fields int) {
	for _, f := range l.Forms {
		if len(f.Fields) > 0 || len(f.MatrixRows) > 0 {
			forms++
		}
		fields += len(f.Fields)
	}
	return
}

// existing returns the logsheets of the plant by code.
func (s *Service) existing(ctx context.Context, plantID int64) (map[string]defs.Logsheet, error) {
	list, err := s.defs.List(ctx, defs.ListFilter{PlantID: &plantID, IncludeInactive: true})
	if err != nil {
		return nil, err
	}
	out := map[string]defs.Logsheet{}
	for _, l := range list {
		out[l.Code] = l
	}
	return out, nil
}

func (s *Service) plantID(ctx context.Context, p *middleware.Principal, code string) (int64, error) {
	plants, err := s.masters.Plants(ctx, p, masters.Filter{})
	if err != nil {
		return 0, err
	}
	for _, pl := range plants {
		if pl.Code == code {
			if !pl.Active {
				break
			}
			return pl.ID, nil
		}
	}
	v := &apperr.ValidationError{}
	v.Add("plant", "The plant "+code+" is not set up (or not active). Add it in pgAdmin or the seed SQL first.")
	return 0, v
}

// Preview reads the file and returns the check table.
func (s *Service) Preview(ctx context.Context, p *middleware.Principal, data []byte, plant string) (Preview, error) {
	wb, plant, pl, err := s.plan(ctx, data, plant)
	if err != nil {
		return Preview{}, err
	}
	out := Preview{Plant: plant, Plants: wb.PlantOrder, Rows: pl.Rows}
	out.Summary.Rows = len(pl.Rows)
	for _, r := range pl.Rows {
		switch r.Status {
		case StatusOK:
			out.Summary.OK++
		case StatusWarning:
			out.Summary.Warnings++
		default:
			out.Summary.Errors++
		}
	}
	have := map[string]defs.Logsheet{}
	if id, err := s.plantID(ctx, p, plant); err == nil {
		if have, err = s.existing(ctx, id); err != nil {
			return Preview{}, err
		}
	}
	for _, l := range pl.Logsheets {
		forms, fields := countFields(l)
		sum := LogsheetSummary{Code: l.Code, Name: l.Name, Forms: forms, Fields: fields, Errors: l.Errors, Action: "create"}
		if ex, ok := have[l.Code]; ok {
			sum.Exists = true
			if ex.DraftVersionID == nil {
				sum.Action, sum.Message = "skip", "It exists and has no draft. Start a new revision first."
			} else {
				sum.Action, sum.Message = "add_to_draft", "It exists. Forms that are not in its draft yet are added."
			}
		}
		if fields == 0 {
			sum.Action, sum.Message = "skip", "No field can be imported."
		}
		out.Logsheets = append(out.Logsheets, sum)
	}
	return out, nil
}

// Apply creates draft logsheets, forms and fields from the good rows. It never changes a
// published version, and it never changes a form that is already in the draft.
// only limits it to some logsheet codes (empty = all).
func (s *Service) Apply(ctx context.Context, p *middleware.Principal, data []byte, plant string, only []string) (Result, error) {
	_, plant, pl, err := s.plan(ctx, data, plant)
	if err != nil {
		return Result{}, err
	}
	plantID, err := s.plantID(ctx, p, plant)
	if err != nil {
		return Result{}, err
	}
	have, err := s.existing(ctx, plantID)
	if err != nil {
		return Result{}, err
	}
	res := Result{Plant: plant}
	for _, l := range pl.Logsheets {
		if len(only) > 0 && !slices.Contains(only, l.Code) {
			continue
		}
		res.Logsheets = append(res.Logsheets, s.applyOne(ctx, p, plantID, l, have))
	}
	if len(res.Logsheets) == 0 {
		v := &apperr.ValidationError{}
		v.Add("logsheets", "No logsheet to import.")
		return Result{}, v
	}
	return res, nil
}

func (s *Service) applyOne(ctx context.Context, p *middleware.Principal, plantID int64, l *planLogsheet, have map[string]defs.Logsheet) ApplyResult {
	r := ApplyResult{Code: l.Code, Status: "skipped"}
	if _, fields := countFields(l); fields == 0 {
		r.Message = "No field can be imported."
		return r
	}
	var draftID int64
	if ex, ok := have[l.Code]; ok {
		if ex.DraftVersionID == nil {
			r.Message = "It exists and has no draft. Start a new revision first."
			return r
		}
		draftID, r.Status = *ex.DraftVersionID, "updated"
	} else {
		d, err := s.defs.Create(ctx, p, defs.LogsheetInput{Code: l.Code, Name: l.Name, PlantID: plantID, Process: l.Process, DocNo: l.DocNo, Frequency: "shift"})
		if err != nil {
			r.Message = "Could not create the logsheet: " + errText(err)
			return r
		}
		draftID, r.Status = *d.DraftVersionID, "created"
	}
	ver, err := s.defs.Version(ctx, draftID)
	if err != nil {
		r.Message = "Could not read the draft: " + errText(err)
		return r
	}
	for _, f := range l.Forms {
		if len(f.Fields) == 0 && len(f.MatrixRows) == 0 {
			continue
		}
		if slices.ContainsFunc(ver.Forms, func(x defs.FormDef) bool { return strings.EqualFold(x.Code, f.Code) }) {
			r.Problem = append(r.Problem, fmt.Sprintf("Form %s is already in the draft. Left as it is.", f.Code))
			continue
		}
		minRows := 0
		if f.Layout == "table" || f.Layout == "header_table" {
			minRows = 1
		}
		form, err := s.defs.CreateForm(ctx, p, draftID, defs.FormInput{Code: f.Code, Name: f.Name, Layout: f.Layout, MatrixRows: f.MatrixRows, MinRows: minRows})
		if err != nil {
			r.Problem = append(r.Problem, fmt.Sprintf("Form %s was not added: %s", f.Code, errText(err)))
			continue
		}
		r.Forms++
		for _, fd := range f.Fields {
			if _, err := s.defs.CreateField(ctx, p, form.ID, fd); err != nil {
				r.Problem = append(r.Problem, fmt.Sprintf("%s.%s was not added: %s", f.Code, fd.Key, errText(err)))
				continue
			}
			r.Fields++
		}
	}
	r.Message = fmt.Sprintf("%d forms and %d fields added to the draft.", r.Forms, r.Fields)
	return r
}

func errText(err error) string {
	var ve *apperr.ValidationError
	if errors.As(err, &ve) && len(ve.Fields) > 0 {
		parts := make([]string, 0, len(ve.Fields))
		for _, f := range ve.Fields {
			parts = append(parts, f.Message)
		}
		return strings.Join(parts, " ")
	}
	return err.Error()
}
