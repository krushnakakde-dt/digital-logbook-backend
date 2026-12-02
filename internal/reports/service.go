package reports

import (
	"context"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"logsheet/internal/platform/apperr"
)

// Service runs the report queries. Admin only (the handler checks the role).
type Service struct {
	pool   *pgxpool.Pool
	repo   repo
	tz     *time.Location
	tzName string
	now    func() time.Time
}

func NewService(pool *pgxpool.Pool, tz *time.Location, tzName string) *Service {
	return &Service{pool: pool, tz: tz, tzName: tzName, now: time.Now}
}

func validDay(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// clean fills the default dates (the last 7 days) and checks the range.
func (s *Service) clean(f *Filter) error {
	today := s.now().In(s.tz).Format("2006-01-02")
	if f.To == "" {
		f.To = today
	}
	if f.From == "" {
		t, _ := time.Parse("2006-01-02", f.To)
		f.From = t.AddDate(0, 0, -6).Format("2006-01-02")
	}
	v := &apperr.ValidationError{}
	switch {
	case !validDay(f.From):
		v.Add("from", "Use a date like 2026-12-01.")
	case !validDay(f.To):
		v.Add("to", "Use a date like 2026-12-01.")
	case f.From > f.To:
		v.Add("to", "The end date must not be before the start date.")
	default:
		a, _ := time.Parse("2006-01-02", f.From)
		b, _ := time.Parse("2006-01-02", f.To)
		if b.Sub(a) > 366*24*time.Hour {
			v.Add("to", "Choose at most one year.")
		}
	}
	return v.OrNil()
}

func badGroup(allowed map[string]groupDef) error {
	v := &apperr.ValidationError{}
	keys := make([]string, 0, len(allowed))
	for k := range allowed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	msg := "Choose one of:"
	for _, k := range keys {
		msg += " " + k
	}
	v.Add("group_by", msg+".")
	return v
}

func pick(allowed map[string]groupDef, key, def string) (string, groupDef, error) {
	if key == "" {
		key = def
	}
	g, ok := allowed[key]
	if !ok {
		return "", groupDef{}, badGroup(allowed)
	}
	return key, g, nil
}

// Run builds one report by name.
func (s *Service) Run(ctx context.Context, name string, f Filter) (Report, error) {
	if err := s.clean(&f); err != nil {
		return Report{}, err
	}
	rep := Report{Name: name, From: f.From, To: f.To}
	var err error
	switch name {
	case NameProduction:
		err = s.production(ctx, f, &rep)
	case NameDowntime:
		err = s.downtime(ctx, f, &rep)
	case NameScrap:
		err = s.scrap(ctx, f, &rep)
	case NameCompliance:
		err = s.compliance(ctx, f, &rep)
	case NameReadings:
		err = s.readings(ctx, f, &rep)
	default:
		return Report{}, apperr.New(apperr.ErrNotFound, "No such report.")
	}
	if rep.Rows == nil {
		rep.Rows = []map[string]any{}
	}
	return rep, err
}

func (s *Service) production(ctx context.Context, f Filter, rep *Report) error {
	key, g, err := pick(productionGroups, f.GroupBy, "machine")
	if err != nil {
		return err
	}
	rep.Title = "Production by " + key
	rep.Columns = []Column{{"group", g.label, false}, {"quantity", "Quantity", true}, {"hours", "Hours", true}, {"entries", "Entries", true}}
	rep.Chart = &Chart{Kind: "bar", X: "group", Y: []string{"quantity"}}
	rep.Rows, err = s.repo.grouped(ctx, s.pool, "rpt_production", g,
		[]string{"sum(r.quantity)::float8", "coalesce(sum(r.hours), 0)::float8", "count(DISTINCT r.entry_id)::float8"},
		[]string{"quantity", "hours", "entries"}, f, "1")
	return err
}

func (s *Service) downtime(ctx context.Context, f Filter, rep *Report) error {
	key, g, err := pick(downtimeGroups, f.GroupBy, "reason")
	if err != nil {
		return err
	}
	rep.Title = "Downtime by " + key
	rep.Columns = []Column{{"group", g.label, false}, {"hours", "Hours", true}, {"count", "Times", true}}
	rep.Chart = &Chart{Kind: "bar", X: "group", Y: []string{"hours"}}
	order := "1"
	if key == "reason" || key == "machine" {
		order = "2 DESC, 1" // biggest first: a Pareto
	}
	rep.Rows, err = s.repo.grouped(ctx, s.pool, "rpt_downtime", g,
		[]string{"sum(r.hours)::float8", "count(*)::float8"}, []string{"hours", "count"}, f, order)
	if err != nil {
		return err
	}
	if key == "reason" || key == "machine" {
		total, run := 0.0, 0.0
		for _, r := range rep.Rows {
			total += r["hours"].(float64)
		}
		for _, r := range rep.Rows {
			run += r["hours"].(float64)
			if total > 0 {
				r["percent"], r["cumulative"] = round1(r["hours"].(float64)/total*100), round1(run/total*100)
			} else {
				r["percent"], r["cumulative"] = 0.0, 0.0
			}
		}
		rep.Columns = append(rep.Columns, Column{"percent", "% of total", true}, Column{"cumulative", "Cumulative %", true})
		rep.Chart = &Chart{Kind: "pareto", X: "group", Y: []string{"hours", "cumulative"}}
	}
	return nil
}

func (s *Service) scrap(ctx context.Context, f Filter, rep *Report) error {
	key, g, err := pick(scrapGroups, f.GroupBy, "type")
	if err != nil {
		return err
	}
	rep.Title = "Scrap by " + key
	rep.Columns = []Column{{"group", g.label, false}, {"quantity", "Quantity", true}, {"entries", "Entries", true}}
	rep.Chart = &Chart{Kind: "bar", X: "group", Y: []string{"quantity"}}
	order := "1"
	if key == "type" || key == "machine" {
		order = "2 DESC, 1"
	}
	rep.Rows, err = s.repo.grouped(ctx, s.pool, "rpt_scrap", g,
		[]string{"sum(r.quantity)::float8", "count(DISTINCT r.entry_id)::float8"}, []string{"quantity", "entries"}, f, order)
	return err
}

func (s *Service) compliance(ctx context.Context, f Filter, rep *Report) error {
	// Days that have not happened yet are not expected.
	today := s.now().In(s.tz).Format("2006-01-02")
	if f.To > today {
		f.To = today
		rep.To = today
	}
	rep.Title = "Compliance: expected and filled logsheets"
	rep.Columns = []Column{{"logsheet", "Logsheet", false}, {"name", "Name", false}, {"expected", "Expected", true},
		{"filled", "Filled", true}, {"missing", "Missing", true}, {"rate", "Filled %", true}, {"avg_delay_min", "Avg minutes after shift end (minus = early)", true}}
	rep.Chart = &Chart{Kind: "bar", X: "logsheet", Y: []string{"expected", "filled"}}
	if f.From > f.To {
		return nil
	}
	var err error
	rep.Rows, err = s.repo.compliance(ctx, s.pool, f, s.tzName)
	return err
}

func (s *Service) readings(ctx context.Context, f Filter, rep *Report) error {
	if f.Parameter == "" {
		rep.Title = "Readings by parameter"
		rep.Columns = []Column{{"parameter", "Parameter", false}, {"machine", "Machine", false}, {"count", "Readings", true},
			{"avg", "Average", true}, {"min", "Lowest", true}, {"max", "Highest", true}, {"out_of_range", "Outside min / max", true}}
		var err error
		rep.Rows, err = s.repo.readingsSummary(ctx, s.pool, f)
		return err
	}
	rep.Title = "Trend: " + f.Parameter
	rep.Columns = []Column{{"date", "Date", false}, {"shift", "Shift", false}, {"machine", "Machine", false}, {"row", "Row", false},
		{"value", "Value", true}, {"min", "Min", true}, {"max", "Max", true}, {"out_of_range", "Outside limits", false}}
	rep.Chart = &Chart{Kind: "line", X: "when", Y: []string{"value", "min", "max"}}
	var err error
	rep.Rows, err = s.repo.readingsTrend(ctx, s.pool, f)
	return err
}
