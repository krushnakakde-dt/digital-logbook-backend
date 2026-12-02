// Package engine is PURE: it holds the rules for logsheet data.
// It imports nothing from the database or HTTP.
//
//   - CheckSchema: the publish checks on a version (forms, fields, keys, formulas …).
//   - Compute: fills app values (machine, shift, date, operator), auto numbers,
//     formulas (calc, duration) and column totals.
//   - Validate: required fields (on submit), number ranges, formats, list values.
//
// The frontend has the same rules in frontend/src/lib/engine for quick feedback.
// Both run the shared cases in backend/testdata/engine_cases.json.
// The backend is the final check.
//
// Entry data is grouped by form code:
//
//	header:        {"F01": {"machine": "RBD-1", ...}}
//	table:         {"F02": {"rows": [{...}], "totals": {...}}}
//	header_table:  {"F02": {"header": {...}, "rows": [{...}], "totals": {...}}}
//	matrix:        {"F03": {"rows": {"NO_PLAN": {...}}, "totals": {...}}}
//	matrix_header: {"F03": {"header": {...}, "rows": {"NO_PLAN": {...}}, "totals": {...}}}
package engine
