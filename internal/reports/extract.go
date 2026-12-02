package reports

import (
	"fmt"
	"strconv"
	"strings"

	"logsheet/internal/engine"
)

// Production is one row of rpt_production.
type Production struct {
	Size     string
	Quantity float64
	Hours    *float64
	Unit     string
}

// Downtime is one row of rpt_downtime.
type Downtime struct {
	Reason string
	Hours  float64
}

// Scrap is one row of rpt_scrap.
type Scrap struct {
	Type     string
	Quantity float64
	Unit     string
}

// Reading is one row of rpt_readings.
type Reading struct {
	Parameter string
	RowLabel  string
	Value     float64
	Min, Max  *float64
	Unit      string
}

// Rows is everything one entry adds to the report tables.
type Rows struct {
	Production []Production
	Downtime   []Downtime
	Scrap      []Scrap
	Readings   []Reading
}

// record is one place where values are read together: the header, plus one row of a table
// or matrix when the form has rows.
type record struct {
	header, row map[string]any
	label       string // matrix row label
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func records(f engine.Form, fd map[string]any) []record {
	var header map[string]any
	switch f.Layout {
	case engine.LayoutHeader:
		return []record{{header: fd}}
	case engine.LayoutHeaderTable, engine.LayoutMatrixHeader:
		header = obj(fd["header"])
	}
	var out []record
	switch f.Layout {
	case engine.LayoutTable, engine.LayoutHeaderTable:
		list, _ := fd["rows"].([]any)
		for _, r := range list {
			if m := obj(r); m != nil {
				out = append(out, record{header: header, row: m})
			}
		}
	case engine.LayoutMatrix, engine.LayoutMatrixHeader:
		rows := obj(fd["rows"])
		for _, mr := range f.MatrixRows {
			if m := obj(rows[mr.Key]); m != nil {
				out = append(out, record{header: header, row: m, label: mr.Label})
			}
		}
	}
	return out
}

// get reads a field's value from the row first (for table and matrix fields) or the header.
func (r record) get(fd engine.Field) any {
	if fd.Part == engine.PartHeader {
		return r.header[fd.Key]
	}
	return r.row[fd.Key]
}

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

func text(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func tagged(f engine.Form, tag string) []engine.Field {
	var out []engine.Field
	for _, fd := range f.Fields {
		if fd.ReportTag == tag {
			out = append(out, fd)
		}
	}
	return out
}

func first(fs []engine.Field) (engine.Field, bool) {
	if len(fs) == 0 {
		return engine.Field{}, false
	}
	return fs[0], true
}

// Extract reads the tagged fields of a submitted entry. It is pure: no database.
func Extract(s engine.Schema, data engine.Data) Rows {
	var out Rows
	for _, f := range s.Forms {
		fd := obj(data[f.Code])
		if fd == nil {
			continue
		}
		recs := records(f, fd)
		prodQty, prodSize, prodHours := tagged(f, engine.TagProductionQty), tagged(f, engine.TagProductionSize), tagged(f, engine.TagProductionHours)
		downHours, downReason := tagged(f, engine.TagDowntimeHours), tagged(f, engine.TagDowntimeReason)
		scrapQty, scrapType := tagged(f, engine.TagScrapQty), tagged(f, engine.TagScrapType)
		readings := tagged(f, engine.TagReading)

		for i, r := range recs {
			// A header field is read once per form, not once per row.
			skip := func(fd engine.Field) bool { return i > 0 && fd.Part == engine.PartHeader }
			// Production: one report row per quantity field and record.
			for _, q := range prodQty {
				if skip(q) {
					continue
				}
				qty, ok := num(r.get(q))
				if !ok {
					continue
				}
				p := Production{Quantity: qty, Unit: q.Unit}
				if sf, ok := first(prodSize); ok {
					p.Size = text(r.get(sf))
				}
				if hf, ok := first(prodHours); ok {
					if h, ok := num(r.get(hf)); ok {
						p.Hours = &h
					}
				}
				out.Production = append(out.Production, p)
			}
			// Downtime: the slots of one record are added up.
			if len(downHours) > 0 {
				total, any := 0.0, false
				for _, hf := range downHours {
					if skip(hf) {
						continue
					}
					if h, ok := num(r.get(hf)); ok {
						total, any = total+h, true
					}
				}
				if any && total > 0 {
					reason := r.label
					if rf, ok := first(downReason); ok && reason == "" {
						reason = text(r.get(rf))
					}
					if reason == "" {
						reason = "Unspecified"
					}
					out.Downtime = append(out.Downtime, Downtime{Reason: reason, Hours: total})
				}
			}
			// Scrap.
			for _, q := range scrapQty {
				if skip(q) {
					continue
				}
				qty, ok := num(r.get(q))
				if !ok || qty == 0 {
					continue
				}
				typ := q.Label
				if tf, ok := first(scrapType); ok {
					if t := text(r.get(tf)); t != "" {
						typ = t
					}
				}
				out.Scrap = append(out.Scrap, Scrap{Type: typ, Quantity: qty, Unit: q.Unit})
			}
			// Readings.
			for _, rf := range readings {
				if skip(rf) {
					continue
				}
				v, ok := num(r.get(rf))
				if !ok {
					continue
				}
				name := rf.Label
				if rf.Section != "" {
					name = rf.Section + " – " + rf.Label
				}
				out.Readings = append(out.Readings, Reading{Parameter: name, RowLabel: r.label, Value: v, Min: rf.Min, Max: rf.Max, Unit: rf.Unit})
			}
		}
	}
	return out
}
