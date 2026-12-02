package engine

import (
	"slices"
	"strconv"
	"strings"
)

// Validate checks data against the schema. Call Compute first.
// In draft mode empty required fields are fine; every other problem is still reported.
func Validate(s Schema, data Data, ctx Context, mode Mode) []Issue {
	var out []Issue
	for _, f := range s.Forms {
		fd := asMap(data[f.Code])
		if f.hasHeader() {
			var h map[string]any
			path := f.Code
			if f.Layout == LayoutHeader {
				h = fd
			} else {
				h = asMap(fd["header"])
				path = f.Code + ".header"
			}
			for _, fl := range f.partFields(PartHeader) {
				if msg := checkValue(fl, h[fl.Key], ctx, mode); msg != "" {
					out = append(out, Issue{Path: path + "." + fl.Key, Form: f.Code, Field: fl.Key, Message: msg})
				}
			}
		}
		rf := f.partFields(f.rowPart())
		switch {
		case f.isTable():
			for i, r := range tableRows(fd) {
				if rowIsEmpty(rf, r) {
					continue
				}
				idx := strconv.Itoa(i)
				for _, fl := range rf {
					if msg := checkValue(fl, r[fl.Key], ctx, mode); msg != "" {
						out = append(out, Issue{Path: f.Code + ".rows." + idx + "." + fl.Key, Form: f.Code, Field: fl.Key, Row: idx, Message: msg})
					}
				}
			}
		case f.isMatrix():
			rows := matrixRows(f, fd)
			for _, mr := range f.MatrixRows {
				r, ok := rows[mr.Key]
				if !ok || rowIsEmpty(rf, r) {
					continue
				}
				for _, fl := range rf {
					if msg := checkValue(fl, r[fl.Key], ctx, mode); msg != "" {
						out = append(out, Issue{Path: f.Code + ".rows." + mr.Key + "." + fl.Key, Form: f.Code, Field: fl.Key, Row: mr.Key, Message: msg})
					}
				}
			}
		}
	}
	return out
}

// checkValue returns a message for a bad value, or "".
func checkValue(f Field, v any, ctx Context, mode Mode) string {
	if f.Type == TypeSignature || f.Type == TypeAutoNumber {
		return ""
	}
	if isEmpty(v) {
		if mode == ModeSubmit && f.Required && !f.Computed() {
			return "Required."
		}
		return ""
	}
	switch f.Type {
	case TypeNumber, TypeCalc, TypeDuration:
		n, ok := toNumber(v)
		if !ok {
			return "Enter a number."
		}
		if f.Min != nil && n < *f.Min {
			return "Must be at least " + fmtNum(*f.Min) + "."
		}
		if f.Max != nil && n > *f.Max {
			return "Must be at most " + fmtNum(*f.Max) + "."
		}
	case TypeText:
		s, ok := v.(string)
		if !ok {
			return "Enter text."
		}
		if len([]rune(s)) > 500 {
			return "Use at most 500 characters."
		}
	case TypeAlnum:
		s, ok := v.(string)
		if !ok {
			if _, isNum := v.(float64); isNum {
				return ""
			}
			return "Enter letters and digits."
		}
		if len([]rune(s)) > 100 {
			return "Use at most 100 characters."
		}
		if !alnumRe.MatchString(s) {
			return "Use only letters, digits, space and . / - _ #."
		}
	case TypeDate:
		s, _ := v.(string)
		if !validDate(s) {
			return "Enter a date (YYYY-MM-DD)."
		}
	case TypeTime:
		if _, ok := minutes(v); !ok {
			return "Enter a time (HH:MM)."
		}
	case TypeDropdown:
		s, _ := v.(string)
		if !slices.Contains(f.Options, s) {
			return "Choose a value from the list."
		}
	case TypeLookup:
		s, ok := v.(string)
		if !ok {
			return "Choose a value from the list."
		}
		if allowed, known := ctx.Lookups[f.MasterRef]; known && !slices.Contains(allowed, s) {
			return "Choose a value from the list."
		}
	case TypeOkNotOk:
		if v != "OK" && v != "NOT_OK" {
			return "Choose OK or Not OK."
		}
	case TypeYesNo:
		if v != "YES" && v != "NO" {
			return "Choose Yes or No."
		}
	}
	return ""
}

func fmtNum(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	return strings.TrimSuffix(s, ".0")
}
