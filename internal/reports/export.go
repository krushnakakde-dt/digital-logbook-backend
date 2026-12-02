package reports

import (
	"bytes"
	"fmt"

	"github.com/xuri/excelize/v2"
)

// XLSX writes a report as an Excel file: the title, the period, then the table.
func XLSX(rep Report) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Report"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#E5E7EB"}, Pattern: 1}})
	_ = f.SetCellValue(sheet, "A1", rep.Title)
	_ = f.SetCellStyle(sheet, "A1", "A1", bold)
	_ = f.SetCellValue(sheet, "A2", fmt.Sprintf("From %s to %s", rep.From, rep.To))
	for c, col := range rep.Columns {
		cell, _ := excelize.CoordinatesToCellName(c+1, 4)
		_ = f.SetCellValue(sheet, cell, col.Label)
		_ = f.SetCellStyle(sheet, cell, cell, head)
		_ = f.SetColWidth(sheet, colName(c), colName(c), 18)
	}
	for r, row := range rep.Rows {
		for c, col := range rep.Columns {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+5)
			v := row[col.Key]
			if b, ok := v.(bool); ok {
				if b {
					v = "Yes"
				} else {
					v = ""
				}
			}
			if p, ok := v.(*float64); ok {
				if p == nil {
					v = nil
				} else {
					v = *p
				}
			}
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func colName(i int) string {
	n, _ := excelize.ColumnNumberToName(i + 1)
	return n
}
