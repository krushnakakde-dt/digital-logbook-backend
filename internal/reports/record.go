package reports

import (
	"context"

	"github.com/jackc/pgx/v5"

	"logsheet/internal/engine"
)

// Source is a submitted entry, as much as the report tables need to know.
type Source struct {
	EntryID, LogsheetID, PlantID, MachineID, ShiftID int64
	Date, Operator                                   string // Date is YYYY-MM-DD
	Schema                                           engine.Schema
	Data                                             engine.Data
}

// Recorder fills and clears the rpt_* tables. Entries call it inside their own transaction.
type Recorder struct{}

// Record copies the tagged values of a submitted entry into the rpt_* tables.
// It first clears the entry's old rows, so it is safe to call twice.
func (Recorder) Record(ctx context.Context, tx pgx.Tx, src Source) error {
	if err := (Recorder{}).Clear(ctx, tx, src.EntryID); err != nil {
		return err
	}
	rows := Extract(src.Schema, src.Data)
	b := &pgx.Batch{}
	for _, p := range rows.Production {
		b.Queue(`INSERT INTO rpt_production (entry_id, logsheet_id, plant_id, machine_id, shift_id, entry_date, operator, size, quantity, hours, unit)
		         VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			src.EntryID, src.LogsheetID, src.PlantID, src.MachineID, src.ShiftID, src.Date, src.Operator, p.Size, p.Quantity, p.Hours, p.Unit)
	}
	for _, d := range rows.Downtime {
		b.Queue(`INSERT INTO rpt_downtime (entry_id, logsheet_id, plant_id, machine_id, shift_id, entry_date, operator, reason, hours)
		         VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			src.EntryID, src.LogsheetID, src.PlantID, src.MachineID, src.ShiftID, src.Date, src.Operator, d.Reason, d.Hours)
	}
	for _, s := range rows.Scrap {
		b.Queue(`INSERT INTO rpt_scrap (entry_id, logsheet_id, plant_id, machine_id, shift_id, entry_date, operator, scrap_type, quantity, unit)
		         VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			src.EntryID, src.LogsheetID, src.PlantID, src.MachineID, src.ShiftID, src.Date, src.Operator, s.Type, s.Quantity, s.Unit)
	}
	for _, r := range rows.Readings {
		b.Queue(`INSERT INTO rpt_readings (entry_id, logsheet_id, plant_id, machine_id, shift_id, entry_date, parameter, row_label, value, min_value, max_value, unit)
		         VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			src.EntryID, src.LogsheetID, src.PlantID, src.MachineID, src.ShiftID, src.Date, r.Parameter, r.RowLabel, r.Value, r.Min, r.Max, r.Unit)
	}
	if b.Len() == 0 {
		return nil
	}
	res := tx.SendBatch(ctx, b)
	defer res.Close()
	for i := 0; i < b.Len(); i++ {
		if _, err := res.Exec(); err != nil {
			return err
		}
	}
	return nil
}

// Clear removes an entry's report rows (on reopen and void).
func (Recorder) Clear(ctx context.Context, tx pgx.Tx, entryID int64) error {
	for _, t := range []string{"rpt_production", "rpt_downtime", "rpt_scrap", "rpt_readings"} {
		if _, err := tx.Exec(ctx, "DELETE FROM "+t+" WHERE entry_id = $1", entryID); err != nil {
			return err
		}
	}
	return nil
}
