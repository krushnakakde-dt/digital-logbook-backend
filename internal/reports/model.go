package reports

// Filter limits a report. From and To are YYYY-MM-DD (both included).
type Filter struct {
	From, To  string
	PlantID   *int64
	MachineID *int64
	GroupBy   string
	Parameter string // readings: show the trend of this parameter
}

// Column describes one column of a report table.
type Column struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Numeric bool   `json:"numeric"`
}

// Chart tells the screen how to draw a report: bars (or a line) of Y against X.
type Chart struct {
	Kind string   `json:"kind"` // bar | line | pareto
	X    string   `json:"x"`
	Y    []string `json:"y"`
}

// Report is a table the screen shows and the Excel export writes.
type Report struct {
	Name    string           `json:"name"`
	Title   string           `json:"title"`
	From    string           `json:"from"`
	To      string           `json:"to"`
	Columns []Column         `json:"columns"`
	Rows    []map[string]any `json:"rows"`
	Chart   *Chart           `json:"chart"`
}

// Names of the reports.
const (
	NameProduction = "production"
	NameDowntime   = "downtime"
	NameScrap      = "scrap"
	NameCompliance = "compliance"
	NameReadings   = "readings"
)
