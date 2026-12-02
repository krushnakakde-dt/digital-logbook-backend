package defs

import (
	"time"

	"logsheet/internal/engine"
	"logsheet/internal/masters"
)

type Logsheet struct {
	ID             int64     `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	PlantID        int64     `json:"plant_id"`
	PlantCode      string    `json:"plant_code"`
	Process        string    `json:"process"`
	DocNo          string    `json:"doc_no"`
	Frequency      string    `json:"frequency"`
	Active         bool      `json:"active"`
	LiveRev        *int      `json:"live_rev"`
	LiveVersionID  *int64    `json:"live_version_id"`
	DraftRev       *int      `json:"draft_rev"`
	DraftVersionID *int64    `json:"draft_version_id"`
	MachineCount   int       `json:"machine_count"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Version struct {
	ID          int64      `json:"id"`
	LogsheetID  int64      `json:"logsheet_id"`
	Rev         int        `json:"rev"`
	Status      string     `json:"status"`
	BasedOnRev  *int       `json:"based_on_rev"`
	CreatedAt   time.Time  `json:"created_at"`
	PublishedAt *time.Time `json:"published_at"`
	FormCount   int        `json:"form_count"`
	FieldCount  int        `json:"field_count"`
}

// LogsheetDetail is one logsheet with its versions and machines.
type LogsheetDetail struct {
	Logsheet
	Versions   []Version `json:"versions"`
	MachineIDs []int64   `json:"machine_ids"`
}

type FieldDef struct {
	ID        int64 `json:"id"`
	FormID    int64 `json:"form_id"`
	SortOrder int   `json:"sort_order"`
	engine.Field
}

type FormDef struct {
	ID         int64              `json:"id"`
	VersionID  int64              `json:"version_id"`
	Code       string             `json:"code"`
	Name       string             `json:"name"`
	Layout     string             `json:"layout"`
	SortOrder  int                `json:"sort_order"`
	MatrixRows []engine.MatrixRow `json:"matrix_rows"`
	MinRows    int                `json:"min_rows"`
	Fields     []FieldDef         `json:"fields"`
}

// VersionDetail is everything the designer and the preview need.
type VersionDetail struct {
	Version
	Logsheet Logsheet                    `json:"logsheet"`
	Forms    []FormDef                   `json:"forms"`
	Lookups  map[string][]masters.Option `json:"lookups"`
}

// Schema turns forms into the engine schema.
func Schema(forms []FormDef) engine.Schema {
	s := engine.Schema{Forms: make([]engine.Form, 0, len(forms))}
	for _, f := range forms {
		ef := engine.Form{Code: f.Code, Name: f.Name, Layout: f.Layout, MatrixRows: f.MatrixRows, MinRows: f.MinRows}
		for _, fd := range f.Fields {
			ef.Fields = append(ef.Fields, fd.Field)
		}
		s.Forms = append(s.Forms, ef)
	}
	return s
}

// LogsheetInput creates or edits a logsheet. Code and plant are set on create only.
type LogsheetInput struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	PlantID   int64  `json:"plant_id"`
	Process   string `json:"process"`
	DocNo     string `json:"doc_no"`
	Frequency string `json:"frequency"`
	Active    *bool  `json:"active"`
}

type FormInput struct {
	Code       string             `json:"code"`
	Name       string             `json:"name"`
	Layout     string             `json:"layout"`
	MatrixRows []engine.MatrixRow `json:"matrix_rows"`
	MinRows    int                `json:"min_rows"`
}

// FieldInput is engine.Field as the designer sends it.
type FieldInput = engine.Field

// ListFilter limits the logsheet list.
type ListFilter struct {
	PlantID         *int64
	Search          string
	IncludeInactive bool
}
