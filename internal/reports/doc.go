// Package reports fills the rpt_* tables when an entry is submitted (and clears
// them on reopen and void), runs the report queries, and exports reports to Excel.
//
// Fields get into the report tables through their report tag (engine.ReportTags):
// production_qty / production_size / production_hours, downtime_hours /
// downtime_reason, scrap_qty / scrap_type and reading. extract.go reads them from
// the entry data and has no database code. record.go writes them inside the
// entry's own transaction.
//
// Reports (admin only): production, downtime (Pareto), scrap, compliance
// (expected and filled, time from shift end to submit) and readings (trend
// against min and max). Each is a table with an optional chart, and each can be
// downloaded as .xlsx.
package reports
