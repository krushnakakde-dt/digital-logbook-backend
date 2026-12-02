package engine

import (
	"encoding/json"
	"strconv"
)

// Data is the entry data: form code -> form data.
type Data = map[string]any

// clone makes a deep copy of JSON-like data, so callers keep their input.
func clone(d Data) Data {
	if d == nil {
		return Data{}
	}
	b, _ := json.Marshal(d)
	out := Data{}
	_ = json.Unmarshal(b, &out)
	return out
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	return m
}

// header returns the map that holds a form's header values.
func header(f Form, fd map[string]any) map[string]any {
	if f.Layout == LayoutHeader {
		return fd
	}
	h := asMap(fd["header"])
	fd["header"] = h
	return h
}

// tableRows returns the rows of a table form, dropping anything that is not an object.
func tableRows(fd map[string]any) []map[string]any {
	list, _ := fd["rows"].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, r := range list {
		if m, ok := r.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// matrixRows returns the rows of a matrix form, keyed by row key. Unknown keys are dropped.
func matrixRows(f Form, fd map[string]any) map[string]map[string]any {
	in := asMap(fd["rows"])
	out := map[string]map[string]any{}
	for _, r := range f.MatrixRows {
		if m, ok := in[r.Key].(map[string]any); ok {
			out[r.Key] = m
		}
	}
	return out
}

// rowIsEmpty: every value the user can type is empty.
func rowIsEmpty(fields []Field, row map[string]any) bool {
	for _, fd := range fields {
		if !fd.Computed() && !isEmpty(row[fd.Key]) {
			return false
		}
	}
	return true
}

// normalize turns numeric strings into numbers for number fields. Bad text stays, so Validate can report it.
func normalize(fields []Field, m map[string]any) {
	for _, fd := range fields {
		if fd.Type != TypeNumber {
			continue
		}
		v, ok := m[fd.Key]
		if !ok {
			continue
		}
		if isEmpty(v) {
			m[fd.Key] = nil
		} else if n, ok := toNumber(v); ok {
			m[fd.Key] = n
		}
	}
}

// runFormulas sets calc and duration fields. It runs a few passes so one formula can use another.
func runFormulas(fields []Field, target map[string]any, env map[string]any) {
	for pass := 0; pass <= len(fields); pass++ {
		changed := false
		for _, fd := range fields {
			if fd.Type != TypeCalc && fd.Type != TypeDuration {
				continue
			}
			var val any
			if fm, err := ParseFormula(fd.Formula); err == nil {
				if n, ok := fm.Eval(env); ok {
					val = n
				}
			}
			if target[fd.Key] != val {
				changed = true
			}
			target[fd.Key] = val
			env[fd.Key] = val
		}
		if !changed {
			return
		}
	}
}

func merge(a, b map[string]any) map[string]any {
	out := make(map[string]any, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// Compute returns a copy of data with every app value filled in:
// app values (machine, shift, date, operator), signatures (if ctx.Signature is set),
// auto numbers, formulas and column totals.
func Compute(s Schema, data Data, ctx Context) Data {
	out := clone(data)
	for _, f := range s.Forms {
		fd := asMap(out[f.Code])
		out[f.Code] = fd

		var h map[string]any
		hf := f.partFields(PartHeader)
		if f.hasHeader() {
			h = header(f, fd)
			normalize(hf, h)
			for _, fl := range hf {
				switch fl.AutoFill {
				case AutoMachine:
					h[fl.Key] = ctx.Machine
				case AutoShift:
					h[fl.Key] = ctx.Shift
				case AutoDate:
					h[fl.Key] = ctx.Date
				case AutoOperator:
					h[fl.Key] = ctx.Operator
				}
				if fl.Type == TypeSignature && ctx.Signature != nil {
					h[fl.Key] = ctx.Signature
				}
			}
			runFormulas(hf, h, merge(h, nil))
		}

		rf := f.partFields(f.rowPart())
		switch {
		case f.isTable():
			rows := tableRows(fd)
			list := make([]any, len(rows))
			for i, r := range rows {
				normalize(rf, r)
				for _, fl := range rf {
					if fl.Type == TypeAutoNumber {
						r[fl.Key] = float64(i + 1)
					}
				}
				runFormulas(rf, r, merge(h, r))
				list[i] = r
			}
			fd["rows"] = list
			fd["totals"] = totals(rf, rows)
		case f.isMatrix():
			rows := matrixRows(f, fd)
			obj := map[string]any{}
			var all []map[string]any
			for _, mr := range f.MatrixRows {
				r, ok := rows[mr.Key]
				if !ok {
					continue
				}
				normalize(rf, r)
				runFormulas(rf, r, merge(h, r))
				obj[mr.Key] = r
				all = append(all, r)
			}
			fd["rows"] = obj
			fd["totals"] = totals(rf, all)
		}
	}
	return out
}

func totals(fields []Field, rows []map[string]any) map[string]any {
	out := map[string]any{}
	for _, fl := range fields {
		if !fl.ShowTotal {
			continue
		}
		sum, any := 0.0, false
		for _, r := range rows {
			if n, ok := toNumber(r[fl.Key]); ok {
				sum += n
				any = true
			}
		}
		if any {
			out[fl.Key] = round6(sum)
		} else {
			out[fl.Key] = nil
		}
	}
	return out
}

// Initial is the data of a new entry: default values, app values and the starting table rows.
func Initial(s Schema, ctx Context) Data {
	d := Data{}
	for _, f := range s.Forms {
		fd := map[string]any{}
		if f.hasHeader() {
			h := header(f, fd)
			for _, fl := range f.partFields(PartHeader) {
				if fl.Default != "" && !fl.Computed() {
					h[fl.Key] = defaultValue(fl)
				}
			}
		}
		switch {
		case f.isTable():
			rows := make([]any, 0, f.MinRows)
			for i := 0; i < f.MinRows; i++ {
				r := map[string]any{}
				for _, fl := range f.partFields(PartTable) {
					if fl.Default != "" && !fl.Computed() {
						r[fl.Key] = defaultValue(fl)
					}
				}
				rows = append(rows, r)
			}
			fd["rows"] = rows
		case f.isMatrix():
			fd["rows"] = map[string]any{}
		}
		d[f.Code] = fd
	}
	return Compute(s, d, ctx)
}

func defaultValue(f Field) any {
	if f.Type == TypeNumber {
		if n, err := strconv.ParseFloat(f.Default, 64); err == nil {
			return n
		}
	}
	return f.Default
}
