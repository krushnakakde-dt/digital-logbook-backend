package reports

import (
	"testing"

	"logsheet/internal/engine"
)

func f(key, tag, part string) engine.Field {
	return engine.Field{Key: key, Label: key, Type: engine.TypeNumber, Part: part, ReportTag: tag}
}

func TestExtract(t *testing.T) {
	min, max := 10.0, 20.0
	reading := f("temp", engine.TagReading, engine.PartMatrix)
	reading.Min, reading.Max, reading.Section = &min, &max, "Ext 1"
	s := engine.Schema{Forms: []engine.Form{
		{Code: "F02", Layout: engine.LayoutTable, Fields: []engine.Field{
			f("size", engine.TagProductionSize, engine.PartTable), f("qty", engine.TagProductionQty, engine.PartTable), f("hrs", engine.TagProductionHours, engine.PartTable)}},
		{Code: "F03", Layout: engine.LayoutMatrix, MatrixRows: []engine.MatrixRow{{Key: "NO_PLAN", Label: "No Plan"}, {Key: "NO_FEED", Label: "No Feed"}},
			Fields: []engine.Field{f("h1", engine.TagDowntimeHours, engine.PartMatrix), f("h2", engine.TagDowntimeHours, engine.PartMatrix)}},
		{Code: "F04", Layout: engine.LayoutTable, Fields: []engine.Field{f("cu", engine.TagScrapQty, engine.PartTable), f("pvc", engine.TagScrapQty, engine.PartTable)}},
		{Code: "F05", Layout: engine.LayoutMatrixHeader, MatrixRows: []engine.MatrixRow{{Key: "SET", Label: "Set"}, {Key: "SET2", Label: "Set 2"}}, Fields: []engine.Field{reading, f("speed", engine.TagReading, engine.PartHeader)}},
	}}
	data := engine.Data{
		"F02": map[string]any{"rows": []any{
			map[string]any{"size": "1.5", "qty": 100.0, "hrs": 4.0},
			map[string]any{"size": "2.5", "qty": "50"},
			map[string]any{"size": "9"}, // no quantity: skipped
		}},
		"F03": map[string]any{"rows": map[string]any{
			"NO_PLAN": map[string]any{"h1": 1.0, "h2": 0.5},
			"NO_FEED": map[string]any{"h1": 0.0},
		}},
		"F04": map[string]any{"rows": []any{map[string]any{"cu": 3.0, "pvc": 0.0}}},
		"F05": map[string]any{"header": map[string]any{"speed": 60.0}, "rows": map[string]any{"SET": map[string]any{"temp": 15.0}, "SET2": map[string]any{"temp": 16.0}}},
	}
	got := Extract(s, data)
	if len(got.Production) != 2 || got.Production[0].Size != "1.5" || got.Production[0].Quantity != 100 || *got.Production[0].Hours != 4 {
		t.Fatalf("production: %+v", got.Production)
	}
	if got.Production[1].Quantity != 50 || got.Production[1].Hours != nil {
		t.Fatalf("production 2: %+v", got.Production[1])
	}
	if len(got.Downtime) != 1 || got.Downtime[0].Reason != "No Plan" || got.Downtime[0].Hours != 1.5 {
		t.Fatalf("downtime: %+v", got.Downtime)
	}
	if len(got.Scrap) != 1 || got.Scrap[0].Type != "cu" || got.Scrap[0].Quantity != 3 {
		t.Fatalf("scrap: %+v", got.Scrap)
	}
	if len(got.Readings) != 3 {
		t.Fatalf("readings: %+v", got.Readings)
	}
	if r := got.Readings[0]; r.Parameter != "Ext 1 – temp" || r.RowLabel != "Set" || r.Value != 15 || *r.Min != 10 || *r.Max != 20 {
		t.Fatalf("reading 0: %+v", r)
	}
	if r := got.Readings[1]; r.Parameter != "speed" || r.Value != 60 {
		t.Fatalf("reading 1: %+v", r)
	}
	if r := got.Readings[2]; r.Value != 16 || r.RowLabel != "Set 2" {
		t.Fatalf("reading 2: %+v", r)
	}
}
