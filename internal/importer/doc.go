// Package importer reads the Field Dictionary .xlsx and creates draft
// logsheets, forms and fields from the good rows. It first returns a check table
// with one line per dictionary row: ok, warning (imported, look at it) or error
// (left out: unknown master, unknown type, duplicate key, layout does not fit).
//
// How a row becomes a field is in plan.go: the layout comes from the Form Register,
// the part from "Entry Mode", the type from "Data Type" and the master from
// "Control / Master / Note". Row labels become matrix rows. A total row turns on
// totals for the number columns of the table. Report tags are set by simple rules
// on the form template (see tag in plan.go).
//
// Apply only adds. It never changes a published version, and it never changes a
// form that is already in the draft. Running it twice is safe.
package importer
