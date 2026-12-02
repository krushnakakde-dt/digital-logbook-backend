package importer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"logsheet/internal/defs"
	"logsheet/internal/engine"
	"logsheet/internal/masters"
	"logsheet/internal/platform/dbtest"
	"logsheet/internal/platform/middleware"
)

var dictHeader = []any{"Field ID", "Plant", "Logsheet Code", "Logsheet", "Form ID", "Form Template", "Form Label on Sheet", "Section / Sub-group",
	"Field Name (Standardised)", "Original Label", "Field Role", "Entry Mode", "UOM", "Spec / Options Printed", "Data Type", "Type Source", "Control / Master / Note", "Repeat #"}

// d builds one Field Dictionary row: plant, logsheet, form, template, section, name, mode, uom, spec, type, control, repeat.
func d(plant, ls, form, tpl, section, name, mode, uom, spec, dt, ctl string, repeat int) []any {
	return []any{ls + "-" + form + "-x", plant, ls, "Logsheet", ls + "-" + form, tpl, "Form", section, name, name, "", mode, uom, spec, dt, "Proposed", ctl, repeat}
}

// workbookBytes makes a small Field Dictionary like the real one (title rows, then the header).
func workbookBytes(t *testing.T, plant, code string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	_ = f.SetSheetName("Sheet1", "Field Dictionary")
	_ = f.SetSheetRow("Field Dictionary", "A1", &[]any{"Field Dictionary – All Plants"})
	_ = f.SetSheetRow("Field Dictionary", "A4", &dictHeader)
	rows := [][]any{
		d(plant, code, "F01", "Basic Details", "—", "Machine no", "Single Entry", "", "", "Dropdown", "Machine master", 1),
		d(plant, code, "F01", "Basic Details", "—", "Shift", "Single Entry", "", "", "Dropdown", "Shift master (1 / 2 / 3)", 1),
		d(plant, code, "F01", "Basic Details", "—", "Operator's Name", "Single Entry", "", "", "Lookup", "Employee master", 1),
		d(plant, code, "F02", "Production Summary", "—", "Size in mm", "Table Column", "", "", "Numeric", "", 1),
		d(plant, code, "F02", "Production Summary", "—", "Production Qty KG", "Table Column", "", "", "Numeric", "", 1),
		d(plant, code, "F02", "Production Summary", "—", "Total", "Total Row", "", "", "Numeric (auto)", "Calculated", 1),
		d(plant, code, "F03", "Breakdown / Idle Time", "—", "From", "Matrix Column", "", "", "Time", "Time picker", 1),
		d(plant, code, "F03", "Breakdown / Idle Time", "—", "To", "Matrix Column", "", "", "Time", "Time picker", 1),
		d(plant, code, "F03", "Breakdown / Idle Time", "—", "Hours", "Matrix Column", "", "", "Duration (auto)", "To − From", 1),
		d(plant, code, "F03", "Breakdown / Idle Time", "—", "No Plan", "Matrix Row", "", "", "Fixed Row (Downtime Reason)", "", 1),
		d(plant, code, "F03", "Breakdown / Idle Time", "—", "No Feed", "Matrix Row", "", "", "Fixed Row (Downtime Reason)", "", 1),
		d(plant, code, "F04", "Production Details", "—", "Colour", "Single Entry", "", "", "Dropdown", "Colour master", 1),
		d(plant, code, "F04", "Production Details", "—", "Mystery", "Single Entry", "", "", "Hologram", "", 1),
		d(plant, code, "F04", "Production Details", "—", "Speed", "Single Entry", "m/s", "", "Numeric", "", 1),
		d(plant, code, "F04", "Production Details", "—", "Speed", "Single Entry", "m/s", "", "Numeric", "", 1),
		d(plant, code, "F04", "Production Details", "—", "Room", "Table Column", "", "", "Numeric", "", 1),
		d("OTHER", "O-1", "F01", "Basic Details", "—", "Ignored", "Single Entry", "", "", "Text", "", 1),
	}
	for i, r := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, 5+i)
		_ = f.SetSheetRow("Field Dictionary", cell, &r)
	}
	// Form Register and Logsheet Register.
	_, _ = f.NewSheet("Form Register")
	_ = f.SetSheetRow("Form Register", "A4", &[]any{"Form ID", "Plant", "Logsheet Code", "Logsheet", "Form Label on Sheet", "Form Template", "Layout Type"})
	regs := [][]any{
		{code + "-F01", plant, code, "RBD", "Common", "Basic Details", "Header fields (single entry)"},
		{code + "-F02", plant, code, "RBD", "Production Summary", "Production Summary", "Line-item table + Total row"},
		{code + "-F03", plant, code, "RBD", "Breakdown", "Breakdown / Idle Time", "Matrix (rows × columns)"},
		{code + "-F04", plant, code, "RBD", "Details", "Production Details", "Header fields (single entry)"},
	}
	for i, r := range regs {
		cell, _ := excelize.CoordinatesToCellName(1, 5+i)
		_ = f.SetSheetRow("Form Register", cell, &r)
	}
	_, _ = f.NewSheet("Logsheet Register")
	_ = f.SetSheetRow("Logsheet Register", "A4", &[]any{"Logsheet Code", "Plant", "Logsheet / Process", "Department / Section", "Seq", "Source Document", "Doc No."})
	_ = f.SetSheetRow("Logsheet Register", "A5", &[]any{code, plant, "Test Rod Breakdown", "", 1, "", "DOC-1"})
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func byLabel(p *plan, label string) CheckRow {
	for _, r := range p.Rows {
		if r.Label == label {
			return r
		}
	}
	return CheckRow{}
}

func TestBuildPlan(t *testing.T) {
	wb, err := parse(workbookBytes(t, "TST", "T-RBD"))
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.PlantOrder) != 2 || wb.PlantOrder[0] != "TST" {
		t.Fatalf("plants: %v", wb.PlantOrder)
	}
	p := build(wb, "TST", func(code string) bool { return code != "colour" })
	if len(p.Logsheets) != 1 || p.Logsheets[0].Name != "Test Rod Breakdown" || p.Logsheets[0].DocNo != "DOC-1" || len(p.Rows) != 16 {
		t.Fatalf("plan: %d logsheets, %d rows", len(p.Logsheets), len(p.Rows))
	}
	forms := p.Logsheets[0].Forms
	if len(forms) != 4 || forms[0].Layout != "header" || forms[1].Layout != "table" || forms[2].Layout != "matrix" {
		t.Fatalf("forms: %+v", forms)
	}
	// F01: the app fills machine, shift and operator.
	f1 := forms[0].Fields
	if len(f1) != 3 || f1[0].AutoFill != "machine" || f1[0].MasterRef != "machines" || f1[1].AutoFill != "shift" || f1[2].AutoFill != "operator" || f1[2].Type != "text" {
		t.Fatalf("F01 fields: %+v", f1)
	}
	// F02: total row turns on totals; tags by name.
	f2 := forms[1].Fields
	if len(f2) != 2 || !f2[1].ShowTotal || f2[1].ReportTag != engine.TagProductionQty || f2[0].ReportTag != engine.TagProductionSize {
		t.Fatalf("F02 fields: %+v", f2)
	}
	// F03: duration from the two times; matrix rows; downtime tag.
	f3 := forms[2]
	if len(f3.MatrixRows) != 2 || f3.MatrixRows[0].Key != "NO_PLAN" || f3.Fields[2].Type != "duration" || f3.Fields[2].Formula != "duration(from, to)" || f3.Fields[2].ReportTag != engine.TagDowntimeHours {
		t.Fatalf("F03: %+v", f3)
	}
	// Problems are named.
	if r := byLabel(p, "Colour"); r.Status != StatusError || !strings.Contains(r.Message, "Unknown master") {
		t.Fatalf("colour: %+v", r)
	}
	if r := byLabel(p, "Mystery"); r.Status != StatusError || !strings.Contains(r.Message, "Unknown type") {
		t.Fatalf("mystery: %+v", r)
	}
	if r := byLabel(p, "Room"); r.Status != StatusError || !strings.Contains(r.Message, "table field") {
		t.Fatalf("room: %+v", r)
	}
	speeds := 0
	for _, r := range p.Rows {
		if r.Label == "Speed" {
			speeds++
			if speeds == 2 && (r.Status != StatusError || !strings.Contains(r.Message, "Duplicate key")) {
				t.Fatalf("second speed: %+v", r)
			}
		}
	}
	if byLabel(p, "Total").Status != StatusOK {
		t.Fatalf("total row: %+v", byLabel(p, "Total"))
	}
	if p.Logsheets[0].Errors != 4 {
		t.Fatalf("errors: %d", p.Logsheets[0].Errors)
	}
}

func TestParseBadFiles(t *testing.T) {
	if _, err := parse([]byte("not excel")); err == nil {
		t.Fatal("a text file must be refused")
	}
	f := excelize.NewFile()
	buf, _ := f.WriteToBuffer()
	if _, err := parse(buf.Bytes()); err == nil || !strings.Contains(err.Error(), "Field Dictionary") && !strings.Contains(fmt.Sprint(err), "file") {
		t.Fatalf("a workbook without the sheet must be refused with a clear message: %v", err)
	}
}

// The real workbook, when it is next to the project: LDC builds with no unexpected error.
func TestRealWorkbook(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "source", "FCL_Plants_Digital_Logsheet.xlsx"))
	if err != nil {
		t.Skip("source workbook not found")
	}
	wb, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	all := func(string) bool { return true }
	p := build(wb, "LDC", all)
	if len(p.Logsheets) != 5 {
		t.Fatalf("LDC logsheets: %d", len(p.Logsheets))
	}
	bad := 0
	for _, r := range p.Rows {
		if r.Status == StatusError {
			bad++
			t.Logf("error %s %s: %s", r.Logsheet, r.Label, r.Message)
		}
	}
	if bad > 0 {
		t.Fatalf("%d LDC rows have errors", bad)
	}
	// Every form the plan builds passes the same checks as publish (without the design checks that need a formula).
	for _, ls := range p.Logsheets {
		for _, f := range ls.Forms {
			if len(f.Fields) == 0 {
				t.Fatalf("%s %s has no fields", ls.Code, f.Code)
			}
		}
		var sc engine.Schema
		for _, f := range ls.Forms {
			sc.Forms = append(sc.Forms, engine.Form{Code: f.Code, Name: f.Name, Layout: f.Layout, MatrixRows: f.MatrixRows, MinRows: 1, Fields: f.Fields})
		}
		for _, is := range engine.CheckSchema(sc, all) {
			t.Errorf("%s publish check: %s %s", ls.Code, is.Path, is.Message)
		}
	}
}

func TestApplyCreatesDraft(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	plantID := dbtest.Plant(t, pool)
	var plantCode string
	if err := pool.QueryRow(ctx, `SELECT code FROM plants WHERE id = $1`, plantID).Scan(&plantCode); err != nil {
		t.Fatal(err)
	}
	ms := masters.NewService(pool)
	ds := defs.NewService(pool, ms)
	admin := &middleware.Principal{UserID: dbtest.User(t, pool, "admin", nil), Role: "admin"}
	svc := NewService(ds, ms)
	code := strings.ToUpper(dbtest.Name("T"))
	wbBytes := workbookBytes(t, plantCode, code)

	pv, err := svc.Preview(ctx, admin, wbBytes, plantCode)
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Logsheets) != 1 || pv.Logsheets[0].Action != "create" || pv.Summary.Errors == 0 {
		t.Fatalf("preview: %+v", pv.Logsheets)
	}
	res, err := svc.Apply(ctx, admin, wbBytes, plantCode, nil)
	if err != nil || len(res.Logsheets) != 1 || res.Logsheets[0].Status != "created" || res.Logsheets[0].Fields == 0 {
		t.Fatalf("apply: %v %+v", err, res)
	}
	list, _ := ds.List(ctx, defs.ListFilter{PlantID: &plantID})
	if len(list) != 1 || list[0].DraftVersionID == nil {
		t.Fatalf("logsheet not created: %+v", list)
	}
	v, err := ds.Version(ctx, *list[0].DraftVersionID)
	if err != nil || len(v.Forms) != 4 { // F04 keeps its one good field (Speed)
		t.Fatalf("forms in draft: %v %d", err, len(v.Forms))
	}
	// Run again: the forms are there, nothing is added twice.
	res2, err := svc.Apply(ctx, admin, wbBytes, plantCode, nil)
	if err != nil || res2.Logsheets[0].Status != "updated" || res2.Logsheets[0].Forms != 0 {
		t.Fatalf("second apply: %v %+v", err, res2)
	}
}
