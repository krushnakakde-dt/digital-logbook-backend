package importer

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"logsheet/internal/platform/apperr"
)

// dictRow is one row of the Field Dictionary sheet.
type dictRow struct {
	Row                                        int // Excel row number
	FieldID, Plant, Logsheet, LogsheetName     string
	FormID, Template, FormLabel, Section, Name string
	Role, Mode, UOM, Spec, DataType, Control   string
	Repeat                                     int
}

type formReg struct{ Label, Template, Layout string }

type logsheetReg struct{ Name, DocNo string }

// workbook is what the importer needs from the Excel file.
type workbook struct {
	Rows       []dictRow
	Forms      map[string]formReg     // by Form ID
	Logsheets  map[string]logsheetReg // by logsheet code
	PlantOrder []string               // plants in the order they first appear
}

func badFile(msg string) error {
	v := &apperr.ValidationError{}
	v.Add("file", msg)
	return v
}

// header finds the header row (the one that starts with "Field ID" or the given first name)
// and returns a map from column name to column index.
func header(rows [][]string, first string) (int, map[string]int, bool) {
	for i, r := range rows {
		if i > 15 {
			break
		}
		if len(r) > 0 && strings.TrimSpace(r[0]) == first {
			m := map[string]int{}
			for c, name := range r {
				m[strings.TrimSpace(name)] = c
			}
			return i, m, true
		}
	}
	return 0, nil, false
}

func cell(r []string, cols map[string]int, name string) string {
	c, ok := cols[name]
	if !ok || c >= len(r) {
		return ""
	}
	return strings.TrimSpace(r[c])
}

func dash(s string) string {
	if s == "—" || s == "-" || s == "–" {
		return ""
	}
	return s
}

// parse reads the three sheets it needs. Missing sheets or columns give one clear message.
func parse(data []byte) (*workbook, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, badFile("This is not an Excel (.xlsx) file.")
	}
	defer f.Close()
	wb := &workbook{Forms: map[string]formReg{}, Logsheets: map[string]logsheetReg{}}

	rows, err := f.GetRows("Field Dictionary")
	if err != nil {
		return nil, badFile("The workbook has no sheet named Field Dictionary.")
	}
	hi, cols, ok := header(rows, "Field ID")
	if !ok {
		return nil, badFile("The Field Dictionary sheet has no header row starting with Field ID.")
	}
	for _, need := range []string{"Plant", "Logsheet Code", "Form ID", "Field Name (Standardised)", "Entry Mode", "Data Type"} {
		if _, ok := cols[need]; !ok {
			return nil, badFile("The Field Dictionary sheet has no column named " + need + ".")
		}
	}
	seen := map[string]bool{}
	for i := hi + 1; i < len(rows); i++ {
		r := rows[i]
		d := dictRow{
			Row: i + 1, FieldID: cell(r, cols, "Field ID"), Plant: cell(r, cols, "Plant"), Logsheet: cell(r, cols, "Logsheet Code"),
			LogsheetName: cell(r, cols, "Logsheet"), FormID: cell(r, cols, "Form ID"), Template: cell(r, cols, "Form Template"),
			FormLabel: cell(r, cols, "Form Label on Sheet"), Section: dash(cell(r, cols, "Section / Sub-group")),
			Name: cell(r, cols, "Field Name (Standardised)"), Role: cell(r, cols, "Field Role"), Mode: cell(r, cols, "Entry Mode"),
			UOM: cell(r, cols, "UOM"), Spec: cell(r, cols, "Spec / Options Printed"), DataType: cell(r, cols, "Data Type"),
			Control: cell(r, cols, "Control / Master / Note"), Repeat: 1,
		}
		if n, err := strconv.Atoi(cell(r, cols, "Repeat #")); err == nil && n > 0 {
			d.Repeat = n
		}
		if d.Plant == "" && d.Logsheet == "" && d.Name == "" {
			continue // blank row
		}
		wb.Rows = append(wb.Rows, d)
		if d.Plant != "" && !seen[d.Plant] {
			seen[d.Plant] = true
			wb.PlantOrder = append(wb.PlantOrder, d.Plant)
		}
	}

	if rows, err := f.GetRows("Form Register"); err == nil {
		if hi, cols, ok := header(rows, "Form ID"); ok {
			for _, r := range rows[hi+1:] {
				if id := cell(r, cols, "Form ID"); id != "" {
					wb.Forms[id] = formReg{Label: cell(r, cols, "Form Label on Sheet"), Template: cell(r, cols, "Form Template"), Layout: cell(r, cols, "Layout Type")}
				}
			}
		}
	}
	if rows, err := f.GetRows("Logsheet Register"); err == nil {
		if hi, cols, ok := header(rows, "Logsheet Code"); ok {
			for _, r := range rows[hi+1:] {
				if c := cell(r, cols, "Logsheet Code"); c != "" {
					wb.Logsheets[c] = logsheetReg{Name: cell(r, cols, "Logsheet / Process"), DocNo: cell(r, cols, "Doc No.")}
				}
			}
		}
	}
	if len(wb.Rows) == 0 {
		return nil, badFile(fmt.Sprintf("The Field Dictionary sheet has no field rows (header found on row %d).", hi+1))
	}
	return wb, nil
}
