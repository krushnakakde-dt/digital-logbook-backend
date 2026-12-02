package importer

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"logsheet/internal/engine"
)

// Check statuses.
const (
	StatusOK      = "ok"      // becomes a field exactly as written
	StatusWarning = "warning" // is imported, but the admin should look at it
	StatusError   = "error"   // is not imported
)

// CheckRow is one line of the check table: one row of the Field Dictionary.
type CheckRow struct {
	Row      int    `json:"row"` // Excel row number
	FieldID  string `json:"field_id"`
	Logsheet string `json:"logsheet"`
	Form     string `json:"form"`
	Label    string `json:"label"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

type planForm struct {
	Code       string
	Name       string
	Layout     string
	Template   string
	MatrixRows []engine.MatrixRow
	Fields     []engine.Field
}

type planLogsheet struct {
	Code, Name, Process, DocNo string
	Forms                      []*planForm
	Errors                     int
}

type plan struct {
	Logsheets []*planLogsheet
	Rows      []CheckRow
}

// listChecker tells whether a master list exists.
type listChecker func(code string) bool

var nonKey = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(nonKey.ReplaceAllString(strings.ToLower(s), "_"), "_")
}

func fieldKey(s string) string {
	k := slug(s)
	if k == "" {
		return ""
	}
	if k[0] >= '0' && k[0] <= '9' {
		k = "f_" + k
	}
	if len(k) > 40 {
		k = strings.Trim(k[:40], "_")
	}
	return k
}

func rowKey(label string, repeat int) string {
	k := strings.ToUpper(slug(label))
	if len(k) > 36 {
		k = k[:36]
	}
	if repeat > 1 {
		k += fmt.Sprintf("_%d", repeat)
	}
	return k
}

func layoutOf(text string) string {
	t := strings.ToLower(text)
	switch {
	case strings.Contains(t, "matrix") && strings.Contains(t, "header"):
		return engine.LayoutMatrixHeader
	case strings.Contains(t, "matrix"):
		return engine.LayoutMatrix
	case strings.Contains(t, "table") && strings.Contains(t, "header"):
		return engine.LayoutHeaderTable
	case strings.Contains(t, "table"):
		return engine.LayoutTable
	case strings.Contains(t, "header"):
		return engine.LayoutHeader
	}
	return ""
}

// masters maps the "Control / Master / Note" text to a master reference.
var masterRefs = map[string]string{
	"machine master":           "machines",
	"shift master (1 / 2 / 3)": "shifts",
	"employee master":          "employees",
	"colour master":            "list:colour",
	"scrap reason master":      "list:scrap_reason",
	"cable type master":        "list:cable_type",
	"customer master":          "list:customer",
	"idle slot / reason":       "list:idle_slot",
	"downtime reason master":   "list:downtime_reason",
	"hard / annealed":          "list:cu_temper",
}

var optionSplit = regexp.MustCompile(`\s*[,;/]\s*`)

// fieldFrom turns one dictionary row into a field. It returns the field and a message:
// warn is shown as a warning, bad as an error (then the field is not used).
func fieldFrom(d dictRow, part string, lists listChecker, st *formState) (fd engine.Field, warn, bad string) {
	fd = engine.Field{Label: d.Name, Unit: d.UOM, Part: part, Section: d.Section}
	dt := strings.ToLower(d.DataType)
	ctl := strings.ToLower(d.Control)
	basic := strings.EqualFold(d.Template, "Basic Details") && part == engine.PartHeader

	switch dt {
	case "numeric":
		fd.Type = engine.TypeNumber
	case "numeric (auto)", "auto-calculated total":
		fd.Type = engine.TypeNumber
		warn = "A calculated value. It is a plain number now: set its formula in the designer."
	case "text":
		fd.Type = engine.TypeText
	case "alphanumeric":
		fd.Type = engine.TypeAlnum
	case "date":
		fd.Type = engine.TypeDate
		if basic && strings.Contains(ctl, "auto") {
			fd.AutoFill = engine.AutoDate
		}
	case "date + shift":
		fd.Type = engine.TypeDate
		if basic {
			fd.AutoFill = engine.AutoDate
		}
		warn = "One field for the date and the shift. It is a date field now: add a shift field if the logsheet needs one."
	case "time":
		fd.Type = engine.TypeTime
	case "ok / not ok":
		fd.Type = engine.TypeOkNotOk
	case "yes / no":
		fd.Type = engine.TypeYesNo
	case "digital signature":
		fd.Type = engine.TypeSignature
	case "auto number":
		fd.Type = engine.TypeAutoNumber
		if part != engine.PartTable {
			fd.Type = engine.TypeNumber
			warn = "An auto number only works in a table. It is a plain number now."
		}
	case "duration (auto)":
		if len(st.times[part]) >= 2 {
			t := st.times[part]
			fd.Type = engine.TypeDuration
			fd.Formula = fmt.Sprintf("duration(%s, %s)", t[len(t)-2], t[len(t)-1])
			st.times[part] = nil
		} else {
			fd.Type = engine.TypeNumber
			warn = "A duration, but the form has no pair of From / To times before it. It is a plain number now."
		}
	case "dropdown", "lookup", "alphanumeric (master)":
		ref, ok := masterRefs[ctl]
		switch {
		case ok:
			fd.Type, fd.MasterRef = engine.TypeLookup, ref
		case dt == "dropdown" && d.Spec != "":
			fd.Type = engine.TypeDropdown
			fd.Options = slices.DeleteFunc(optionSplit.Split(d.Spec, -1), func(s string) bool { return s == "" })
		default:
			bad = "Unknown master: " + d.Control + ". Add the list in pgAdmin or change the field in the designer."
			return
		}
	default:
		bad = "Unknown type: " + d.DataType + "."
		return
	}

	// An alphanumeric field that points to the machine master is the machine.
	if dt == "alphanumeric" && ctl == "machine master" && basic {
		fd.Type, fd.MasterRef = engine.TypeLookup, "machines"
	}
	if fd.Type == engine.TypeLookup && fd.MasterRef != "" && strings.HasPrefix(fd.MasterRef, "list:") && !lists(strings.TrimPrefix(fd.MasterRef, "list:")) {
		bad = "Unknown master: the list " + strings.TrimPrefix(fd.MasterRef, "list:") + " does not exist."
		return
	}
	if basic {
		switch {
		case fd.MasterRef == "machines":
			fd.AutoFill = engine.AutoMachine
		case fd.MasterRef == "shifts":
			fd.AutoFill = engine.AutoShift
		case fd.MasterRef == "employees" && strings.HasPrefix(strings.ToLower(d.Name), "operator"):
			fd.Type, fd.MasterRef, fd.AutoFill = engine.TypeText, "", engine.AutoOperator
		}
	}
	if fd.Type == engine.TypeTime {
		st.times[part] = append(st.times[part], "")
	}
	return
}

// formState is what one form needs while its rows are read.
type formState struct {
	times map[string][]string // keys of time fields not yet used by a duration, per part
	keys  map[string]bool
}

func newFormState() *formState {
	return &formState{times: map[string][]string{}, keys: map[string]bool{}}
}

// uniqueKey picks the key of a field. A repeated label gets the repeat number, or the
// section name. It returns "" when the key is a true duplicate.
func (st *formState) uniqueKey(d dictRow) string {
	base := fieldKey(d.Name)
	if base == "" {
		return ""
	}
	try := []string{base}
	if d.Repeat > 1 {
		try = []string{fieldKey(fmt.Sprintf("%s_%d", d.Name, d.Repeat))}
	}
	if d.Section != "" {
		try = append(try, fieldKey(d.Section+"_"+d.Name))
		if d.Repeat > 1 {
			try = append(try, fieldKey(fmt.Sprintf("%s_%s_%d", d.Section, d.Name, d.Repeat)))
		}
	}
	for _, k := range try {
		if k != "" && !st.keys[k] && engine.ValidFieldKey(k) {
			return k
		}
	}
	return ""
}

var (
	reQty        = regexp.MustCompile(`(?i)\b(qty|quantity)\b`)
	reHours      = regexp.MustCompile(`(?i)\b(hrs?|hours)\b`)
	reProduction = regexp.MustCompile(`(?i)production`)
	reTotal      = regexp.MustCompile(`(?i)total`)
	reKg         = regexp.MustCompile(`(?i)^kgs?$`)
)

// tag sets the report tags of the forms of one logsheet by simple rules on the template.
func tag(ls *planLogsheet) {
	hasSummary := slices.ContainsFunc(ls.Forms, func(f *planForm) bool { return strings.EqualFold(f.Template, "Production Summary") })
	for _, f := range ls.Forms {
		tpl := strings.ToLower(f.Template)
		matrix := f.Layout == engine.LayoutMatrix || f.Layout == engine.LayoutMatrixHeader
		for i := range f.Fields {
			fd := &f.Fields[i]
			isNum := fd.Type == engine.TypeNumber
			switch {
			case tpl == "production summary":
				switch {
				case isNum && reQty.MatchString(fd.Label):
					fd.ReportTag = engine.TagProductionQty
				case strings.HasPrefix(strings.ToLower(fd.Label), "size"):
					fd.ReportTag = engine.TagProductionSize
				case isNum && reHours.MatchString(fd.Label):
					fd.ReportTag = engine.TagProductionHours
				}
			case tpl == "production details" && !hasSummary:
				if isNum && reProduction.MatchString(fd.Label) && !reTotal.MatchString(fd.Label) {
					fd.ReportTag = engine.TagProductionQty
				}
			case tpl == "scrap details":
				if isNum && reKg.MatchString(strings.TrimSpace(fd.Unit)) {
					fd.ReportTag = engine.TagScrapQty
				} else if fd.Type == engine.TypeLookup && fd.MasterRef == "list:scrap_reason" {
					fd.ReportTag = engine.TagScrapType
				}
			case tpl == "process parameters":
				if isNum {
					fd.ReportTag = engine.TagReading
				}
			}
			if matrix && fd.Type == engine.TypeDuration {
				fd.ReportTag = engine.TagDowntimeHours
			}
		}
	}
}

// build turns the dictionary rows of one plant into a plan and its check table.
func build(wb *workbook, plantCode string, lists listChecker) *plan {
	p := &plan{}
	lsByCode := map[string]*planLogsheet{}
	formByID := map[string]*planForm{}
	states := map[*planForm]*formState{}
	totals := map[*planForm]bool{}
	bad := map[string]bool{} // forms with a layout we cannot read

	add := func(d dictRow, status, msg string) {
		p.Rows = append(p.Rows, CheckRow{Row: d.Row, FieldID: d.FieldID, Logsheet: d.Logsheet, Form: formCode(d.FormID), Label: d.Name, Status: status, Message: msg})
	}

	for _, d := range wb.Rows {
		if d.Plant != plantCode {
			continue
		}
		ls := lsByCode[d.Logsheet]
		if ls == nil {
			reg := wb.Logsheets[d.Logsheet]
			name := reg.Name
			if name == "" {
				name = d.LogsheetName
			}
			ls = &planLogsheet{Code: d.Logsheet, Name: name, DocNo: reg.DocNo, Process: processOf(d.Logsheet)}
			lsByCode[d.Logsheet] = ls
			p.Logsheets = append(p.Logsheets, ls)
		}
		fm := formByID[d.FormID]
		if fm == nil && !bad[d.FormID] {
			reg, ok := wb.Forms[d.FormID]
			layout := layoutOf(reg.Layout)
			if !ok {
				layout = ""
			}
			if layout == "" {
				bad[d.FormID] = true
			} else {
				label := reg.Label
				if label == "" {
					label = d.FormLabel
				}
				tpl := reg.Template
				if tpl == "" {
					tpl = d.Template
				}
				fm = &planForm{Code: formCode(d.FormID), Name: label, Layout: layout, Template: tpl}
				formByID[d.FormID] = fm
				states[fm] = newFormState()
				ls.Forms = append(ls.Forms, fm)
			}
		}
		if fm == nil {
			add(d, StatusError, "The form "+d.FormID+" is not in the Form Register, or its layout is not known.")
			ls.Errors++
			continue
		}
		st := states[fm]
		matrix := fm.Layout == engine.LayoutMatrix || fm.Layout == engine.LayoutMatrixHeader

		switch {
		case d.Mode == "Total Row":
			if fm.Layout != engine.LayoutTable && fm.Layout != engine.LayoutHeaderTable {
				add(d, StatusError, "A total row, but the form layout has no table.")
				ls.Errors++
				continue
			}
			totals[fm] = true
			add(d, StatusOK, "Turns on the total row for the number columns of this table.")
			continue
		case d.Mode == "Matrix Row" || d.Role == "Row Label":
			if !matrix {
				add(d, StatusError, "A row label, but the form layout has no matrix.")
				ls.Errors++
				continue
			}
			k := rowKey(d.Name, d.Repeat)
			if !engine.ValidRowKey(k) {
				add(d, StatusError, "The row label cannot make a row key.")
				ls.Errors++
				continue
			}
			if slices.ContainsFunc(fm.MatrixRows, func(r engine.MatrixRow) bool { return r.Key == k }) {
				add(d, StatusOK, "Same matrix row as an earlier line. Not added twice.")
				continue
			}
			fm.MatrixRows = append(fm.MatrixRows, engine.MatrixRow{Key: k, Label: d.Name})
			add(d, StatusOK, "Becomes a matrix row.")
			continue
		}

		part := ""
		switch d.Mode {
		case "Single Entry":
			part = engine.PartHeader
		case "Table Column":
			part = engine.PartTable
		case "Matrix Column":
			part = engine.PartMatrix
		default:
			add(d, StatusError, "Unknown entry mode: "+d.Mode+".")
			ls.Errors++
			continue
		}
		if !slices.Contains(engine.PartsFor(fm.Layout), part) {
			add(d, StatusError, fmt.Sprintf("A %s field, but the form layout is %s.", part, fm.Layout))
			ls.Errors++
			continue
		}
		fd, warn, badMsg := fieldFrom(d, part, lists, st)
		if badMsg != "" {
			add(d, StatusError, badMsg)
			ls.Errors++
			continue
		}
		key := st.uniqueKey(d)
		if key == "" {
			add(d, StatusError, "Duplicate key: another field in this form already has the key "+fieldKey(d.Name)+".")
			ls.Errors++
			// A time field that was queued for a duration has no key now: remove it.
			if fd.Type == engine.TypeTime {
				st.times[part] = st.times[part][:len(st.times[part])-1]
			}
			continue
		}
		fd.Key = key
		st.keys[key] = true
		if fd.Type == engine.TypeTime {
			st.times[part][len(st.times[part])-1] = key
		}
		fm.Fields = append(fm.Fields, fd)
		switch {
		case warn != "":
			add(d, StatusWarning, warn)
		case key != fieldKey(d.Name):
			add(d, StatusWarning, "The label is used twice in this form. The key is "+key+".")
		default:
			add(d, StatusOK, "Becomes a "+strings.ReplaceAll(fd.Type, "_", " ")+" field.")
		}
	}
	for _, ls := range p.Logsheets {
		for _, f := range ls.Forms {
			if totals[f] {
				for i := range f.Fields {
					if f.Fields[i].Part == engine.PartTable && f.Fields[i].Type == engine.TypeNumber {
						f.Fields[i].ShowTotal = true
					}
				}
			}
		}
		tag(ls)
	}
	return p
}

func formCode(formID string) string {
	if i := strings.LastIndex(formID, "-"); i >= 0 {
		return formID[i+1:]
	}
	return formID
}

func processOf(logsheetCode string) string {
	if i := strings.Index(logsheetCode, "-"); i >= 0 {
		return logsheetCode[i+1:]
	}
	return ""
}
