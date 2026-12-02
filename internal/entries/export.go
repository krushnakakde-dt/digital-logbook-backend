package entries

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"

	"logsheet/internal/defs"
	"logsheet/internal/engine"
)

func cellText(v any) any {
	switch x := v.(type) {
	case nil:
		return ""
	case map[string]any: // a signature
		if n, ok := x["name"].(string); ok {
			return n
		}
		return ""
	case float64, string, bool:
		return x
	}
	return fmt.Sprint(v)
}

func asObj(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	return m
}

func fieldsOf(f defs.FormDef, part string) []defs.FieldDef {
	var out []defs.FieldDef
	for _, fd := range f.Fields {
		if fd.Part == part {
			out = append(out, fd)
		}
	}
	return out
}

func sheetName(f defs.FormDef, used map[string]bool) string {
	n := strings.NewReplacer(`\`, " ", "/", " ", "?", " ", "*", " ", "[", " ", "]", " ", ":", " ").Replace(f.Code + " " + f.Name)
	if len(n) > 31 {
		n = n[:31]
	}
	for used[strings.ToLower(n)] {
		n = n[:len(n)-1] + "_"
	}
	used[strings.ToLower(n)] = true
	return n
}

// ExcelBytes writes one entry as an Excel file: a Summary sheet and one sheet per form.
func ExcelBytes(d EntryDetail) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#E5E7EB"}, Pattern: 1}})

	_ = f.SetSheetName("Sheet1", "Summary")
	summary := [][]any{
		{"Logsheet", d.LogsheetCode + " – " + d.LogsheetName},
		{"Revision", d.Rev}, {"Machine", d.MachineCode + " – " + d.MachineName}, {"Date", d.EntryDate},
		{"Shift", d.ShiftCode}, {"Status", d.Status}, {"Created by", d.CreatedByName},
	}
	if d.SubmittedName != nil && d.SubmittedAt != nil {
		summary = append(summary, []any{"Submitted by", *d.SubmittedName}, []any{"Submitted at", d.SubmittedAt.Format("2006-01-02 15:04")})
	}
	for i, row := range summary {
		_ = f.SetSheetRow("Summary", fmt.Sprintf("A%d", i+1), &row)
		_ = f.SetCellStyle("Summary", fmt.Sprintf("A%d", i+1), fmt.Sprintf("A%d", i+1), bold)
	}
	_ = f.SetColWidth("Summary", "A", "A", 16)
	_ = f.SetColWidth("Summary", "B", "B", 40)

	used := map[string]bool{"summary": true}
	for _, form := range d.Forms {
		sh := sheetName(form, used)
		if _, err := f.NewSheet(sh); err != nil {
			return nil, err
		}
		fd := asObj(d.Data[form.Code])
		row := 1
		put := func(vals ...any) {
			cell, _ := excelize.CoordinatesToCellName(1, row)
			_ = f.SetSheetRow(sh, cell, &vals)
			row++
		}
		style := func(r int, n int, s int) {
			a, _ := excelize.CoordinatesToCellName(1, r)
			b, _ := excelize.CoordinatesToCellName(n, r)
			_ = f.SetCellStyle(sh, a, b, s)
		}
		put(form.Name)
		style(1, 1, bold)
		row++

		hasHeader := form.Layout == engine.LayoutHeader || form.Layout == engine.LayoutHeaderTable || form.Layout == engine.LayoutMatrixHeader
		if hasHeader {
			hv := fd
			if form.Layout != engine.LayoutHeader {
				hv = asObj(fd["header"])
			}
			for _, fld := range fieldsOf(form, engine.PartHeader) {
				put(fld.Label, cellText(hv[fld.Key]))
			}
			row++
		}
		switch form.Layout {
		case engine.LayoutTable, engine.LayoutHeaderTable:
			cols := fieldsOf(form, engine.PartTable)
			labels := make([]any, len(cols))
			for i, c := range cols {
				labels[i] = c.Label
			}
			put(labels...)
			style(row-1, len(cols), head)
			list, _ := fd["rows"].([]any)
			for _, r := range list {
				m := asObj(r)
				vals := make([]any, len(cols))
				for i, c := range cols {
					vals[i] = cellText(m[c.Key])
				}
				put(vals...)
			}
			if totals := asObj(fd["totals"]); len(totals) > 0 {
				vals := make([]any, len(cols))
				for i, c := range cols {
					if i == 0 {
						vals[i] = "Total"
					} else if t, ok := totals[c.Key]; ok {
						vals[i] = cellText(t)
					}
				}
				put(vals...)
				style(row-1, len(cols), bold)
			}
		case engine.LayoutMatrix, engine.LayoutMatrixHeader:
			cols := fieldsOf(form, engine.PartMatrix)
			labels := make([]any, 0, len(cols)+1)
			labels = append(labels, "")
			for _, c := range cols {
				labels = append(labels, c.Label)
			}
			put(labels...)
			style(row-1, len(labels), head)
			rows := asObj(fd["rows"])
			for _, mr := range form.MatrixRows {
				m := asObj(rows[mr.Key])
				vals := []any{mr.Label}
				for _, c := range cols {
					vals = append(vals, cellText(m[c.Key]))
				}
				put(vals...)
			}
		}
		_ = f.SetColWidth(sh, "A", "A", 28)
		_ = f.SetColWidth(sh, "B", "L", 16)
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
