package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"
)

// The bases of a year report: the calendar year, or the bee year from
// 1 August to 31 July.
const (
	BasisCalendar = "calendar"
	BasisBeeYear  = "beeyear"
)

// YearPeriod is the period of a year report, as days of the club time
// zone: From and To are the first and the last day, WinterStart and
// WinterEnd the days of wintering (1 November) and of the end of winter
// (1 May), Cutoff the day the hives are counted.
type YearPeriod struct {
	Basis                  string
	Year                   int
	From, To               time.Time
	WinterStart, WinterEnd time.Time
	Cutoff                 time.Time
}

// NewYearPeriod returns the period of year on basis in loc. The winter
// of a bee year is its own (1.11. of year to 1.5. of the next), that of a
// calendar year the one that ends in it. cutoff is a day of loc; zero
// takes 1 January of year.
func NewYearPeriod(basis string, year int, cutoff time.Time, loc *time.Location) (YearPeriod, error) {
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, loc) }
	p := YearPeriod{Basis: basis, Year: year}
	switch basis {
	case BasisCalendar:
		p.From, p.WinterStart = day(year, time.January, 1), day(year-1, time.November, 1)
	case BasisBeeYear:
		p.From, p.WinterStart = day(year, time.August, 1), day(year, time.November, 1)
	default:
		return YearPeriod{}, fmt.Errorf("store: unknown basis %q", basis)
	}
	p.To = p.From.AddDate(1, 0, -1)
	p.WinterEnd = day(p.WinterStart.Year()+1, time.May, 1)
	p.Cutoff = day(year, time.January, 1)
	if !cutoff.IsZero() {
		p.Cutoff = startOfDay(cutoff, loc)
	}
	return p, nil
}

// YearFigures are the figures of a year report, of one hive or of all.
type YearFigures struct {
	HoneyKg float64
	FeedKg  float64
	// FeedUnweighed counts feedings whose mass is not known (a volume
	// without density, a feed of free text).
	FeedUnweighed int
	Treatments    int
	Inspections   int
	// Wintered counts hives ACTIVE on the day of wintering, Overwintered
	// those ACTIVE on the day the winter ends, Losses the changes to DEAD
	// after the one and up to the other.
	Wintered, Overwintered, Losses int
	// Active counts hives ACTIVE on the cutoff day.
	Active int
}

func (f *YearFigures) add(o YearFigures) {
	f.HoneyKg += o.HoneyKg
	f.FeedKg += o.FeedKg
	f.FeedUnweighed += o.FeedUnweighed
	f.Treatments += o.Treatments
	f.Inspections += o.Inspections
	f.Wintered += o.Wintered
	f.Overwintered += o.Overwintered
	f.Losses += o.Losses
	f.Active += o.Active
}

// YearHive is a hive in a year report with the apiary it stands at now.
type YearHive struct {
	HiveID, Name, ApiaryName string
	YearFigures
}

// ApiaryAmount is a sum of an apiary in a year report: kg of honey, or a
// number of hives.
type ApiaryAmount struct {
	// ApiaryID is nil for an apiary deleted since; Name is its copy then.
	ApiaryID *string
	Name     string
	Kg       float64
	Count    int
}

// YearReport is the year report of a keeper: only numbers and the names
// of hives and apiaries, never notes.
type YearReport struct {
	YearPeriod
	Hives []YearHive
	Total YearFigures
	// HoneyByApiary is the honey by the apiary of its harvest, ActiveByApiary
	// the hives ACTIVE on the cutoff day by the apiary they stood at then;
	// both by name.
	HoneyByApiary, ActiveByApiary []ApiaryAmount
}

// statusEvent is a change of status or apiary of a hive at a time.
type statusEvent struct {
	at       string
	from, to string
	fromName string
	toName   string
}

// yearHive is what the report needs of a hive.
type yearHive struct {
	id, name, apiary, apiaryName, status string
	since                                string
	changes, moves                       []statusEvent
}

// statusOn returns the status of h at the end of day (its last change
// before the next day; before the first change its status before it,
// without changes the one of today) and whether h existed then.
func (h yearHive) statusOn(day time.Time) (string, bool) {
	end := FormatTime(day.AddDate(0, 0, 1))
	if h.since >= end {
		return "", false
	}
	return valueOn(h.changes, end, h.status), true
}

// apiaryOn is statusOn for the apiary, with its name.
func (h yearHive) apiaryOn(day time.Time) (string, string) {
	end := FormatTime(day.AddDate(0, 0, 1))
	for i := len(h.moves) - 1; i >= 0; i-- {
		if h.moves[i].at < end {
			return h.moves[i].to, h.moves[i].toName
		}
	}
	if len(h.moves) > 0 {
		return h.moves[0].from, h.moves[0].fromName
	}
	return h.apiary, h.apiaryName
}

// valueOn is the value of events (oldest first) before end: to of the
// last one before it, else from of the first one, else now.
func valueOn(events []statusEvent, end, now string) string {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].at < end {
			return events[i].to
		}
	}
	if len(events) > 0 && events[0].from != "" {
		return events[0].from
	}
	return now
}

// YearReport returns the year report of p over the apiaries actor owns
// (shares do not count). Honey is the HARVEST actions of finished
// harvests, feed the derived mass of feedings, inspections the completed
// ones, all dated in the period. Status and apiary at a day are worked
// back from the status changes and moves; without them the status and
// apiary of today count from the installation date, else from creation.
func (s *Store) YearReport(ctx context.Context, actor Actor, p YearPeriod) (YearReport, error) {
	sub := sql.Named("sub", actor.Sub)
	from, to := sql.Named("from", FormatTime(p.From)), sql.Named("to", FormatTime(p.To.AddDate(0, 0, 1)))
	hives, err := s.yearHives(ctx, sub)
	if err != nil {
		return YearReport{}, err
	}
	figures := map[string]*YearFigures{}
	for _, h := range hives {
		figures[h.id] = &YearFigures{}
	}
	honey := map[string]*ApiaryAmount{}
	own := `JOIN hives h ON h.id = ac.hive_id JOIN apiaries a ON a.id = h.apiary_id
		WHERE a.owner_sub = :sub AND ac.date >= :from AND ac.date < :to`
	err = eachRow(ctx, s.db, `SELECT ac.hive_id, hv.apiary_id, ap.name, ha.amount, ha.unit FROM actions ac
		JOIN harvest_actions ha ON ha.action_id = ac.id JOIN harvests hv ON hv.id = ac.harvest_id AND hv.status = 'COMPLETED'
		JOIN apiaries ap ON ap.id = hv.apiary_id `+own, func(r *sql.Rows) error {
		var hive, apiary, name, unit string
		var amount float64
		if err := r.Scan(&hive, &apiary, &name, &amount, &unit); err != nil {
			return err
		}
		kg := amount
		if unit == "g" {
			kg = amount / 1000
		}
		figures[hive].HoneyKg += kg
		a := honey[apiary]
		if a == nil {
			id := apiary
			a = &ApiaryAmount{ApiaryID: &id, Name: name}
			honey[apiary] = a
		}
		a.Kg += kg
		return nil
	}, sub, from, to)
	if err != nil {
		return YearReport{}, err
	}
	err = eachRow(ctx, s.db, `SELECT ac.hive_id, COALESCE(SUM(f.amount_g), 0), SUM(f.amount_g IS NULL) FROM actions ac
		JOIN feeding_actions f ON f.action_id = ac.id `+own+` GROUP BY ac.hive_id`, func(r *sql.Rows) error {
		var hive string
		var g float64
		var n int
		if err := r.Scan(&hive, &g, &n); err != nil {
			return err
		}
		figures[hive].FeedKg, figures[hive].FeedUnweighed = g/1000, n
		return nil
	}, sub, from, to)
	if err != nil {
		return YearReport{}, err
	}
	err = eachRow(ctx, s.db, `SELECT ac.hive_id, COUNT(*) FROM actions ac `+own+` AND ac.type = 'TREATMENT' GROUP BY ac.hive_id`,
		func(r *sql.Rows) error {
			var hive string
			var n int
			err := r.Scan(&hive, &n)
			figures[hive].Treatments = n
			return err
		},
		sub, from, to)
	if err != nil {
		return YearReport{}, err
	}
	err = eachRow(ctx, s.db, `SELECT i.hive_id, COUNT(*) FROM inspections i JOIN hives h ON h.id = i.hive_id JOIN apiaries a ON a.id = h.apiary_id
		WHERE a.owner_sub = :sub AND i.status = 'COMPLETED' AND i.date >= :from AND i.date < :to GROUP BY i.hive_id`,
		func(r *sql.Rows) error {
			var hive string
			var n int
			err := r.Scan(&hive, &n)
			figures[hive].Inspections = n
			return err
		},
		sub, from, to)
	if err != nil {
		return YearReport{}, err
	}

	out := YearReport{YearPeriod: p, Hives: []YearHive{}, HoneyByApiary: []ApiaryAmount{}, ActiveByApiary: []ApiaryAmount{}}
	active := map[string]*ApiaryAmount{}
	lossFrom, lossTo := FormatTime(p.WinterStart.AddDate(0, 0, 1)), FormatTime(p.WinterEnd.AddDate(0, 0, 1))
	for _, h := range hives {
		f := figures[h.id]
		if st, ok := h.statusOn(p.WinterStart); ok && st == StatusActive {
			f.Wintered = 1
		}
		if st, ok := h.statusOn(p.WinterEnd); ok && st == StatusActive {
			f.Overwintered = 1
		}
		for _, c := range h.changes {
			if c.to == StatusDead && c.at >= lossFrom && c.at < lossTo {
				f.Losses++
			}
		}
		if st, ok := h.statusOn(p.Cutoff); ok && st == StatusActive {
			f.Active = 1
			id, name := h.apiaryOn(p.Cutoff)
			key := id
			if key == "" {
				key = "\x00" + name
			}
			a := active[key]
			if a == nil {
				a = &ApiaryAmount{Name: name}
				if id != "" {
					a.ApiaryID = &id
				}
				active[key] = a
			}
			a.Count++
		}
		if !h.inReport(p, *f) {
			continue
		}
		out.Hives = append(out.Hives, YearHive{HiveID: h.id, Name: h.name, ApiaryName: h.apiaryName, YearFigures: *f})
		out.Total.add(*f)
	}
	for _, a := range honey {
		out.HoneyByApiary = append(out.HoneyByApiary, *a)
	}
	for _, a := range active {
		out.ActiveByApiary = append(out.ActiveByApiary, *a)
	}
	for _, l := range [][]ApiaryAmount{out.HoneyByApiary, out.ActiveByApiary} {
		sort.Slice(l, func(i, j int) bool { return l[i].Name < l[j].Name })
	}
	return out, nil
}

// inReport tells whether h shows in the report of p: it has figures, or
// it existed in the period and was not given up before it began.
func (h yearHive) inReport(p YearPeriod, f YearFigures) bool {
	if f != (YearFigures{}) {
		return true
	}
	if h.since >= FormatTime(p.To.AddDate(0, 0, 1)) {
		return false
	}
	st, ok := h.statusOn(p.From.AddDate(0, 0, -1))
	if !ok {
		return true
	}
	return st == StatusActive || st == StatusInactive || st == StatusUnknown
}

// yearHives loads the hives of the apiaries of sub with their changes of
// status and their moves, oldest first, by apiary and name.
func (s *Store) yearHives(ctx context.Context, sub sql.NamedArg) ([]yearHive, error) {
	var hives []yearHive
	index := map[string]int{}
	err := eachRow(ctx, s.db, `SELECT h.id, h.name, a.id, a.name, h.status, COALESCE(h.installation_date, h.created_at)
		FROM hives h JOIN apiaries a ON a.id = h.apiary_id WHERE a.owner_sub = :sub ORDER BY a.name, a.id, h.name, h.id`,
		func(r *sql.Rows) error {
			var h yearHive
			if err := r.Scan(&h.id, &h.name, &h.apiary, &h.apiaryName, &h.status, &h.since); err != nil {
				return err
			}
			index[h.id] = len(hives)
			hives = append(hives, h)
			return nil
		}, sub)
	if err != nil {
		return nil, err
	}
	err = eachRow(ctx, s.db, `SELECT ac.hive_id, ac.date, COALESCE(sc.from_status, ''), sc.to_status FROM actions ac
		JOIN status_change_actions sc ON sc.action_id = ac.id JOIN hives h ON h.id = ac.hive_id JOIN apiaries a ON a.id = h.apiary_id
		WHERE a.owner_sub = :sub ORDER BY ac.date, ac.created_at, ac.rowid`, func(r *sql.Rows) error {
		var hive string
		var e statusEvent
		if err := r.Scan(&hive, &e.at, &e.from, &e.to); err != nil {
			return err
		}
		h := &hives[index[hive]]
		h.changes = append(h.changes, e)
		return nil
	}, sub)
	if err != nil {
		return nil, err
	}
	// The name of an apiary that still exists is the one of today.
	err = eachRow(ctx, s.db, `SELECT m.hive_id, m.date, COALESCE(m.from_apiary_id, ''), COALESCE(m.to_apiary_id, ''),
		COALESCE(f.name, m.from_name), COALESCE(t.name, m.to_name) FROM hive_moves m
		LEFT JOIN apiaries f ON f.id = m.from_apiary_id LEFT JOIN apiaries t ON t.id = m.to_apiary_id
		JOIN hives h ON h.id = m.hive_id JOIN apiaries a ON a.id = h.apiary_id
		WHERE a.owner_sub = :sub ORDER BY m.date, m.rowid`, func(r *sql.Rows) error {
		var hive string
		var e statusEvent
		if err := r.Scan(&hive, &e.at, &e.from, &e.to, &e.fromName, &e.toName); err != nil {
			return err
		}
		h := &hives[index[hive]]
		h.moves = append(h.moves, e)
		return nil
	}, sub)
	if err != nil {
		return nil, err
	}
	return hives, nil
}

// eachRow runs query and calls fn for every row.
func eachRow(ctx context.Context, q querier, query string, fn func(*sql.Rows) error, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("store: year report: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return fmt.Errorf("store: year report: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: year report: %w", err)
	}
	return nil
}
