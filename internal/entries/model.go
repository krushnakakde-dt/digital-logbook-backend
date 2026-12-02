package entries

import (
	"time"

	"logsheet/internal/defs"
	"logsheet/internal/engine"
	"logsheet/internal/masters"
)

// Setup is what the operator home page needs.
type Setup struct {
	Machines []masters.Machine `json:"machines"`
	Shifts   []masters.Shift   `json:"shifts"`
	Current  CurrentShift      `json:"current"`
}

// CurrentShift is the shift running now and its shift date (plant time zone).
type CurrentShift struct {
	ShiftID *int64 `json:"shift_id"`
	Date    string `json:"date"`
	Today   string `json:"today"`
}

// TodayItem is one logsheet for a machine, date and shift, with its entry if any.
type TodayItem struct {
	LogsheetID   int64      `json:"logsheet_id"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	Rev          int        `json:"rev"`
	EntryID      *int64     `json:"entry_id"`
	Status       string     `json:"status"` // todo | draft | reopened | submitted
	ReopenReason string     `json:"reopen_reason"`
	UpdatedAt    *time.Time `json:"updated_at"`
}

// Entry is one filled logsheet.
type Entry struct {
	ID            int64       `json:"id"`
	LogsheetID    int64       `json:"logsheet_id"`
	LogsheetCode  string      `json:"logsheet_code"`
	LogsheetName  string      `json:"logsheet_name"`
	VersionID     int64       `json:"version_id"`
	Rev           int         `json:"rev"`
	PlantID       int64       `json:"plant_id"`
	MachineID     int64       `json:"machine_id"`
	MachineCode   string      `json:"machine_code"`
	MachineName   string      `json:"machine_name"`
	ShiftID       int64       `json:"shift_id"`
	ShiftCode     string      `json:"shift_code"`
	ShiftName     string      `json:"shift_name"`
	EntryDate     string      `json:"entry_date"`
	Status        string      `json:"status"`
	Data          engine.Data `json:"data"`
	LockVersion   int         `json:"lock_version"`
	CreatedBy     int64       `json:"created_by"`
	CreatedByName string      `json:"created_by_name"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
	SubmittedBy   *int64      `json:"submitted_by"`
	SubmittedName *string     `json:"submitted_by_name"`
	SubmittedAt   *time.Time  `json:"submitted_at"`
	ReopenReason  string      `json:"reopen_reason"`
	VoidReason    string      `json:"void_reason"`
}

// EntryDetail is an entry with everything needed to draw and check it.
type EntryDetail struct {
	Entry
	Forms   []defs.FormDef              `json:"forms"`
	Lookups map[string][]masters.Option `json:"lookups"`
	Context engine.Context              `json:"context"`
	Issues  []engine.Issue              `json:"issues"`
}

type OpenInput struct {
	LogsheetID int64  `json:"logsheet_id"`
	MachineID  int64  `json:"machine_id"`
	ShiftID    int64  `json:"shift_id"`
	Date       string `json:"date"`
}

type SaveInput struct {
	Data        engine.Data `json:"data"`
	LockVersion int         `json:"lock_version"`
}

type SubmitInput struct {
	Data        engine.Data `json:"data"`
	LockVersion int         `json:"lock_version"`
	Password    string      `json:"password"`
}

// SaveResult is returned after a save: the computed data and the draft issues.
type SaveResult struct {
	Data        engine.Data    `json:"data"`
	LockVersion int            `json:"lock_version"`
	Issues      []engine.Issue `json:"issues"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

// HistoryItem is one of the operator's recent entries.
type HistoryItem struct {
	ID           int64      `json:"id"`
	LogsheetCode string     `json:"logsheet_code"`
	LogsheetName string     `json:"logsheet_name"`
	Rev          int        `json:"rev"`
	MachineCode  string     `json:"machine_code"`
	ShiftCode    string     `json:"shift_code"`
	EntryDate    string     `json:"entry_date"`
	Status       string     `json:"status"`
	UpdatedAt    time.Time  `json:"updated_at"`
	SubmittedAt  *time.Time `json:"submitted_at"`
}
