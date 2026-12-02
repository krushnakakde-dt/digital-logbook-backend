package engine

// Layouts.
const (
	LayoutHeader       = "header"
	LayoutTable        = "table"
	LayoutMatrix       = "matrix"
	LayoutHeaderTable  = "header_table"
	LayoutMatrixHeader = "matrix_header"
)

// Parts: where a field sits inside its form.
const (
	PartHeader = "header"
	PartTable  = "table"
	PartMatrix = "matrix"
)

// Field types.
const (
	TypeNumber     = "number"
	TypeCalc       = "calc" // number from a formula
	TypeText       = "text"
	TypeAlnum      = "alnum"    // letters, digits and a few signs
	TypeDate       = "date"     // YYYY-MM-DD
	TypeTime       = "time"     // HH:MM
	TypeDuration   = "duration" // hours from a formula, usually duration(from, to)
	TypeDropdown   = "dropdown" // one of Options
	TypeLookup     = "lookup"   // one code of a master list (MasterRef)
	TypeOkNotOk    = "ok_notok" // OK | NOT_OK
	TypeYesNo      = "yes_no"   // YES | NO
	TypeAutoNumber = "auto_number"
	TypeSignature  = "signature" // filled by the app on submit
)

// AllTypes lists every field type, in the order the designer shows them.
var AllTypes = []string{TypeNumber, TypeCalc, TypeText, TypeAlnum, TypeDate, TypeTime, TypeDuration,
	TypeDropdown, TypeLookup, TypeOkNotOk, TypeYesNo, TypeAutoNumber, TypeSignature}

// App values a field can take from the entry.
const (
	AutoMachine  = "machine"
	AutoShift    = "shift"
	AutoDate     = "date"
	AutoOperator = "operator"
)

// Schema is one logsheet version: its forms in order.
type Schema struct {
	Forms []Form `json:"forms"`
}

type Form struct {
	Code       string      `json:"code"`
	Name       string      `json:"name"`
	Layout     string      `json:"layout"`
	MatrixRows []MatrixRow `json:"matrix_rows"`
	MinRows    int         `json:"min_rows"`
	Fields     []Field     `json:"fields"`
}

type MatrixRow struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type Field struct {
	Key       string   `json:"key"`
	Label     string   `json:"label"`
	Type      string   `json:"type"`
	Part      string   `json:"part"`
	Section   string   `json:"section"`
	Unit      string   `json:"unit"`
	Required  bool     `json:"required"`
	Min       *float64 `json:"min"`
	Max       *float64 `json:"max"`
	Options   []string `json:"options"`
	MasterRef string   `json:"master_ref"`
	Default   string   `json:"default_value"`
	Formula   string   `json:"formula"`
	AutoFill  string   `json:"auto_fill"`
	ReadOnly  bool     `json:"read_only"`
	ShowTotal bool     `json:"show_total"`
	ReportTag string   `json:"report_tag"`
}

// Context is what the app knows about the entry being filled.
type Context struct {
	Date     string `json:"date"`     // YYYY-MM-DD, plant time zone
	Machine  string `json:"machine"`  // machine code
	Shift    string `json:"shift"`    // shift code
	Operator string `json:"operator"` // operator name

	// Lookups holds the allowed codes per master_ref (e.g. "list:colour").
	// A master_ref that is missing here is not checked.
	Lookups map[string][]string `json:"lookups"`

	// Signature, when set, is written into every signature field (on submit).
	Signature map[string]any `json:"signature,omitempty"`
}

// Issue is one problem with one value.
type Issue struct {
	Path    string `json:"path"` // e.g. F02.rows.1.weight or F01.machine
	Form    string `json:"form"`
	Field   string `json:"field"`
	Row     string `json:"row,omitempty"` // row index (table) or row key (matrix)
	Message string `json:"message"`
}

// Mode tells Validate how strict to be.
type Mode string

const (
	ModeDraft  Mode = "draft"  // required fields may be empty
	ModeSubmit Mode = "submit" // everything must be right
)

// Computed reports whether the app, not the user, sets the field's value.
func (f Field) Computed() bool {
	switch f.Type {
	case TypeCalc, TypeDuration, TypeAutoNumber, TypeSignature:
		return true
	}
	return f.AutoFill != ""
}

func (f Form) hasHeader() bool {
	return f.Layout == LayoutHeader || f.Layout == LayoutHeaderTable || f.Layout == LayoutMatrixHeader
}

func (f Form) isTable() bool  { return f.Layout == LayoutTable || f.Layout == LayoutHeaderTable }
func (f Form) isMatrix() bool { return f.Layout == LayoutMatrix || f.Layout == LayoutMatrixHeader }

// partFields returns the fields of one part, in order.
func (f Form) partFields(part string) []Field {
	var out []Field
	for _, fd := range f.Fields {
		if fd.Part == part {
			out = append(out, fd)
		}
	}
	return out
}

// rowPart is the part used for rows: table or matrix.
func (f Form) rowPart() string {
	if f.isMatrix() {
		return PartMatrix
	}
	return PartTable
}

// Report tags. A field with a tag is copied into the rpt_* tables when its entry is submitted.
const (
	TagProductionQty   = "production_qty"   // quantity produced (one report row per table row or header)
	TagProductionSize  = "production_size"  // size of that production row (text or number)
	TagProductionHours = "production_hours" // hours run for that production row
	TagDowntimeHours   = "downtime_hours"   // hours lost (matrix row = reason; slots are added up)
	TagDowntimeReason  = "downtime_reason"  // reason, for downtime in a table (a matrix row label is the reason)
	TagScrapQty        = "scrap_qty"        // scrap weight
	TagScrapType       = "scrap_type"       // scrap type; without it the label of the quantity field is the type
	TagReading         = "reading"          // a process reading; checked against its min and max in trends
)

// ReportTags lists every report tag, in the order the designer shows them.
var ReportTags = []string{TagProductionQty, TagProductionSize, TagProductionHours, TagDowntimeHours,
	TagDowntimeReason, TagScrapQty, TagScrapType, TagReading}

// ValidReportTag reports whether t is empty or a known tag.
func ValidReportTag(t string) bool {
	if t == "" {
		return true
	}
	for _, x := range ReportTags {
		if x == t {
			return true
		}
	}
	return false
}
