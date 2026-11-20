package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"
)

// Temperaments of a round.
const (
	TemperamentCalm      = "calm"
	TemperamentDefensive = "defensive"
)

// RoundObservations are what the round prefills from the last inspection
// of a hive (RoundObservations of Stockkarte); nil where not observed.
type RoundObservations struct {
	QueenSeen    *bool
	Eggs         *bool
	QueenCells   *bool
	Temperament  *string
	BroodFrames  *int
	StoresFrames *int
}

// roundObservations is roundObservations of Stockkarte's
// today.service.ts.
func roundObservations(rows []Observation) RoundObservations {
	byType := make(map[string]Observation, len(rows))
	for _, r := range rows {
		byType[r.Type] = r
	}
	num := func(t string) *float64 { return byType[t].Number }
	flag := func(t string) *bool { return byType[t].Flag }
	isTrue := func(t string) bool { f := flag(t); return f != nil && *f }
	greater := func(v *float64) *bool {
		if v == nil {
			return nil
		}
		b := *v > 0
		return &b
	}
	round := func(v float64) *int {
		n := int(math.Floor(v + 0.5)) // Math.round
		return &n
	}
	var o RoundObservations
	o.QueenSeen = flag("queen_seen")
	o.Eggs = greater(num("eggs_frames"))
	if o.QueenCells = flag("swarm_cells"); o.QueenCells == nil {
		o.QueenCells = greater(num("queen_cells"))
	}
	if isTrue("additional_calm") {
		t := TemperamentCalm
		o.Temperament = &t
	}
	if isTrue("additional_defensive") || isTrue("additional_aggressive") {
		t := TemperamentDefensive
		o.Temperament = &t
	}
	uncapped, capped := num("uncapped_brood_frames"), num("capped_brood_frames")
	if uncapped != nil || capped != nil {
		sum := 0.0
		for _, v := range []*float64{uncapped, capped} {
			if v != nil {
				sum += *v
			}
		}
		o.BroodFrames = round(sum)
	}
	if honey := num("honey_frames"); honey != nil {
		o.StoresFrames = round(*honey)
	}
	return o
}

// RoundLast is the last completed inspection of a hive before today.
type RoundLast struct {
	Date time.Time
	RoundObservations
}

// RoundHive is one active hive in the round at an apiary.
type RoundHive struct {
	ID, Name string
	// Warn is true while an open (SCHEDULED or OVERDUE) inspection lies
	// before now.
	Warn bool
	// Last is nil without a completed inspection before today.
	Last *RoundLast
	// LastFeeding and LastTreatment are the dates of the latest FEEDING
	// and TREATMENT action.
	LastFeeding, LastTreatment *time.Time
	// OpenInspection is the latest open inspection up to the end of today,
	// DoneInspection the latest completed one of today.
	OpenInspection, DoneInspection *string
	// ActiveQueen is the current queen, nil without one.
	ActiveQueen *Queen
}

// Round is the round at an apiary (getRound of Stockkarte): its active
// hives by position, then name.
type Round struct {
	ApiaryID, ApiaryName string
	Hives                []RoundHive
}

// Round returns the round at apiary, which actor must reach (else
// ErrNotFound). Today is the day of the store clock in the club time
// zone. The number of queries does not depend on the number of hives.
func (s *Store) Round(ctx context.Context, actor Actor, apiary string) (Round, error) {
	return round(ctx, s.db, actor, apiary, s.now(), s.loc)
}

func round(ctx context.Context, q querier, actor Actor, apiary string, now time.Time, loc *time.Location) (Round, error) {
	r := Round{Hives: []RoundHive{}}
	err := q.QueryRowContext(ctx, accessCTE+`SELECT a.id, a.name FROM apiaries a JOIN access x ON x.apiary_id = a.id WHERE a.id = :id`,
		actor.args(sql.Named("id", apiary))...).Scan(&r.ApiaryID, &r.ApiaryName)
	if errors.Is(err, sql.ErrNoRows) {
		return Round{}, ErrNotFound
	}
	if err != nil {
		return Round{}, fmt.Errorf("store: round: %w", err)
	}
	today := startOfDay(now, loc)
	const latest = ` ORDER BY i.date DESC, i.id DESC LIMIT 1)`
	rows, err := q.QueryContext(ctx, `SELECT h.id, h.name,
		EXISTS (SELECT 1 FROM inspections i WHERE i.hive_id = h.id AND i.status IN ('SCHEDULED', 'OVERDUE') AND i.date < :now),
		(SELECT i.id FROM inspections i WHERE i.hive_id = h.id AND i.status IN ('SCHEDULED', 'OVERDUE') AND i.date < :tomorrow`+latest+`,
		(SELECT i.id FROM inspections i WHERE i.hive_id = h.id AND i.status = 'COMPLETED' AND i.date >= :today AND i.date < :tomorrow`+latest+`,
		(SELECT i.id FROM inspections i WHERE i.hive_id = h.id AND i.status = 'COMPLETED' AND i.date < :today`+latest+`,
		(SELECT i.date FROM inspections i WHERE i.hive_id = h.id AND i.status = 'COMPLETED' AND i.date < :today`+latest+`,
		(SELECT max(ac.date) FROM actions ac WHERE ac.hive_id = h.id AND ac.type = 'FEEDING'),
		(SELECT max(ac.date) FROM actions ac WHERE ac.hive_id = h.id AND ac.type = 'TREATMENT')
		FROM hives h WHERE h.apiary_id = :apiary AND h.status = 'ACTIVE'
		ORDER BY h.position_row NULLS LAST, h.position_col NULLS LAST, h.name, h.id`,
		sql.Named("apiary", apiary), sql.Named("now", FormatTime(now)), sql.Named("today", FormatTime(today)),
		sql.Named("tomorrow", FormatTime(today.AddDate(0, 0, 1))))
	if err != nil {
		return Round{}, fmt.Errorf("store: round: %w", err)
	}
	lastOf := map[string]int{} // inspection → index of the hive
	for rows.Next() {
		var h RoundHive
		var open, done, last, lastDate, feeding, treatment sql.NullString
		if err := rows.Scan(&h.ID, &h.Name, &h.Warn, &open, &done, &last, &lastDate, &feeding, &treatment); err != nil {
			rows.Close()
			return Round{}, fmt.Errorf("store: round: %w", err)
		}
		h.OpenInspection, h.DoneInspection = optString(open), optString(done)
		if h.LastFeeding, err = optParseTime(feeding); err != nil {
			rows.Close()
			return Round{}, err
		}
		if h.LastTreatment, err = optParseTime(treatment); err != nil {
			rows.Close()
			return Round{}, err
		}
		if last.Valid {
			d, err := parseTime(lastDate.String)
			if err != nil {
				rows.Close()
				return Round{}, err
			}
			h.Last = &RoundLast{Date: d}
			lastOf[last.String] = len(r.Hives)
		}
		r.Hives = append(r.Hives, h)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return Round{}, fmt.Errorf("store: round: %w", err)
	}
	hiveIDs := make([]string, len(r.Hives))
	for i, h := range r.Hives {
		hiveIDs[i] = h.ID
	}
	queens, err := currentQueens(ctx, q, hiveIDs)
	if err != nil {
		return Round{}, err
	}
	for i := range r.Hives {
		if qu, ok := queens[r.Hives[i].ID]; ok {
			r.Hives[i].ActiveQueen = &qu
		}
	}
	if len(lastOf) == 0 {
		return r, nil
	}
	ids := make([]string, 0, len(lastOf))
	for id := range lastOf {
		ids = append(ids, id)
	}
	obs, err := observationsOf(ctx, q, ids)
	if err != nil {
		return Round{}, err
	}
	for id, i := range lastOf {
		r.Hives[i].Last.RoundObservations = roundObservations(obs[id])
	}
	return r, nil
}
