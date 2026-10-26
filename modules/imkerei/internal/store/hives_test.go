package store

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"
)

// countingQuerier counts the queries it passes on.
type countingQuerier struct {
	q       querier
	queries int
}

func (c *countingQuerier) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	c.queries++
	return c.q.QueryRowContext(ctx, query, args...)
}

func (c *countingQuerier) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	c.queries++
	return c.q.QueryContext(ctx, query, args...)
}

// TestFillHivesQueries: the stats with scores and observations of the
// last inspections take as many queries for one hive as for five.
func TestFillHivesQueries(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	hives := []Hive{f.hive}
	for i := 1; i < 5; i++ {
		h, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: fmt.Sprintf("Volk %d", i)})
		if err != nil {
			t.Fatal(err)
		}
		hives = append(hives, h)
	}
	for i, h := range hives {
		for day := 1; day <= 2; day++ {
			strength, capped := float64(i+day), 0.0
			overall := 7.5
			in := Inspection{HiveID: h.ID, Date: time.Date(2026, 10, day, 10, 0, 0, 0, time.UTC),
				Observations: []Observation{{Type: "strength", Number: &strength}, {Type: "capped_brood", Number: &capped}}}
			if day == 2 && i%2 == 0 {
				in.Scores.Overall = &overall
			}
			if _, err := s.CreateInspection(ctx, f.owner, in); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, boxes := range []bool{false, true} {
		counts := map[int]int{}
		for _, n := range []int{1, 5} {
			list := make([]Hive, n)
			copy(list, hives)
			c := &countingQuerier{q: s.db}
			if err := fillHives(ctx, c, list, boxes); err != nil {
				t.Fatal(err)
			}
			counts[n] = c.queries
			for i, h := range list {
				last := h.Last
				if last.Date == nil || last.Date.Day() != 2 || len(last.Observations) != 2 || *last.Strength != float64(i+2) ||
					*last.PreviousStrength != float64(i+1) || (last.Scores.Overall != nil) != (i%2 == 0) {
					t.Errorf("boxes %v, %d hives: hive %d: %+v", boxes, n, i, last)
				}
			}
		}
		if counts[1] != counts[5] {
			t.Errorf("boxes %v: %d queries for one hive, %d for five", boxes, counts[1], counts[5])
		}
	}
}
