package entries

import "time"

// SearchFilter is what the admin Entries page filters on. Empty fields are not used.
type SearchFilter struct {
	PlantID    *int64
	LogsheetID *int64
	MachineID  *int64
	ShiftID    *int64
	OperatorID *int64 // created or submitted by this user
	Status     string // draft | reopened | submitted | void
	DateFrom   string // YYYY-MM-DD
	DateTo     string
	Limit      int
	Offset     int
}

// SearchRow is one entry in the admin list.
type SearchRow struct {
	ID            int64      `json:"id"`
	LogsheetID    int64      `json:"logsheet_id"`
	LogsheetCode  string     `json:"logsheet_code"`
	LogsheetName  string     `json:"logsheet_name"`
	Rev           int        `json:"rev"`
	PlantCode     string     `json:"plant_code"`
	MachineCode   string     `json:"machine_code"`
	ShiftCode     string     `json:"shift_code"`
	EntryDate     string     `json:"entry_date"`
	Status        string     `json:"status"` // draft | reopened | submitted | void
	CreatedByName string     `json:"created_by_name"`
	SubmittedName *string    `json:"submitted_by_name"`
	SubmittedAt   *time.Time `json:"submitted_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// SearchResult is one page of rows plus the total count.
type SearchResult struct {
	Rows  []SearchRow `json:"rows"`
	Total int         `json:"total"`
}

// LogItem is one line of an entry's change log.
type LogItem struct {
	ID       int64     `json:"id"`
	Action   string    `json:"action"`
	UserName string    `json:"user_name"`
	At       time.Time `json:"at"`
	Reason   string    `json:"reason"`
	Changes  []change  `json:"changes"`
}

// ReasonInput carries the reason for a reopen or a void.
type ReasonInput struct {
	Reason string `json:"reason"`
}
