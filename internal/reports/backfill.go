package reports

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"logsheet/internal/engine"
	"logsheet/internal/platform/db"
)

// SchemaLoader gives the schema of one logsheet version.
type SchemaLoader func(ctx context.Context, versionID int64) (engine.Schema, error)

// Backfill fills the rpt_* tables again for every submitted entry.
// Use it after report tags change. It is safe to run many times.
// It returns how many entries it read.
func Backfill(ctx context.Context, pool *pgxpool.Pool, load SchemaLoader) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT e.id, e.version_id, e.logsheet_id, l.plant_id, e.machine_id, e.shift_id,
		       to_char(e.entry_date, 'YYYY-MM-DD'), coalesce(u.full_name, ''), e.data
		  FROM entries e
		  JOIN logsheets l ON l.id = e.logsheet_id
		  LEFT JOIN users u ON u.id = coalesce(e.submitted_by, e.created_by)
		 WHERE e.status = 'submitted'
		 ORDER BY e.id`)
	if err != nil {
		return 0, err
	}
	var srcs []Source
	var vids []int64
	for rows.Next() {
		var s Source
		var vid int64
		var raw []byte
		if err := rows.Scan(&s.EntryID, &vid, &s.LogsheetID, &s.PlantID, &s.MachineID, &s.ShiftID, &s.Date, &s.Operator, &raw); err != nil {
			rows.Close()
			return 0, err
		}
		if err := json.Unmarshal(raw, &s.Data); err != nil {
			rows.Close()
			return 0, fmt.Errorf("entry %d: %w", s.EntryID, err)
		}
		srcs, vids = append(srcs, s), append(vids, vid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	schemas := map[int64]engine.Schema{}
	for i := range srcs {
		sc, ok := schemas[vids[i]]
		if !ok {
			if sc, err = load(ctx, vids[i]); err != nil {
				return 0, err
			}
			schemas[vids[i]] = sc
		}
		srcs[i].Schema = sc
	}
	err = db.InTx(ctx, pool, func(tx pgx.Tx) error {
		for _, s := range srcs {
			if err := (Recorder{}).Record(ctx, tx, s); err != nil {
				return fmt.Errorf("entry %d: %w", s.EntryID, err)
			}
		}
		return nil
	})
	return len(srcs), err
}
