package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestYears: the rules of R1-a with an injected clock (AK 7). Each step
// posts a year and wants a status and code; the steps of a case share a
// database.
func TestYears(t *testing.T) {
	type step struct {
		body   any
		status int
		code   string
	}
	y := func(year int) map[string]any { return map[string]any{"year": year} }
	ok := func(year int) step { return step{y(year), http.StatusCreated, ""} }
	for _, tc := range []struct {
		name  string
		now   time.Time
		steps []step
		open  []int
	}{
		{"first is the previous year", noon("2026-11-25"), []step{ok(2025)}, []int{2025}},
		{"first is the current year", noon("2026-11-25"), []step{ok(2026)}, []int{2026}},
		{"first is 2000", noon("2026-11-25"), []step{ok(2000)}, []int{2000}},
		{"first in the future", noon("2026-11-25"), []step{{y(2027), 400, "invalid"}}, nil},
		{"first before 2000", noon("2026-11-25"), []step{{y(1999), 400, "invalid"}}, nil},
		{"next up to the current year + 1", noon("2026-11-25"), []step{ok(2025), ok(2026), ok(2027), {y(2028), 400, "invalid"}}, []int{2025, 2026, 2027}},
		{"gap", noon("2026-11-25"), []step{ok(2024), {y(2026), 409, "year_not_next"}}, []int{2024}},
		{"before the first", noon("2026-11-25"), []step{ok(2025), {y(2024), 409, "year_not_next"}}, []int{2025}},
		{"twice", noon("2026-11-25"), []step{ok(2025), ok(2026), {y(2025), 409, "year_exists"}, {y(2026), 409, "year_exists"}}, []int{2025, 2026}},
		{"new year in Berlin, still old year in UTC", time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC), []step{ok(2027)}, []int{2027}},
		{"old year in Berlin", time.Date(2026, 12, 31, 22, 59, 0, 0, time.UTC), []step{{y(2027), 400, "invalid"}}, nil},
		{"next on new year's day in Berlin", time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC), []step{ok(2026), ok(2027), ok(2028), {y(2029), 400, "invalid"}}, []int{2026, 2027, 2028}},
		{"year as text", noon("2026-11-25"), []step{{map[string]any{"year": "2026"}, 400, "invalid"}}, nil},
		{"year missing", noon("2026-11-25"), []step{{map[string]any{}, 400, "invalid"}}, nil},
		{"year null", noon("2026-11-25"), []step{{map[string]any{"year": nil}, 400, "invalid"}}, nil},
		{"year with fraction", noon("2026-11-25"), []step{{`{"year":2026.5}`, 400, "invalid"}}, nil},
		{"unknown field", noon("2026-11-25"), []step{{map[string]any{"year": 2026, "state": "CLOSED"}, 400, "invalid"}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, "2026-11-25")
			e.now = tc.now
			setup := e.signIn("sub-setup", RightRead, RightSetup)
			for i, s := range tc.steps {
				w := e.do(setup, "POST", "/api/years", s.body)
				if s.code == "" {
					mustStatus(t, w, s.status)
					continue
				}
				if w.Code != s.status {
					t.Fatalf("step %d: %d %s", i, w.Code, w.Body.String())
				}
				wantError(t, w, s.status, s.code)
			}
			years := decodeBody[[]store.Year](t, e.do(setup, "GET", "/api/years", nil))
			if len(years) != len(tc.open) {
				t.Fatalf("years %+v, want %v", years, tc.open)
			}
			for i, year := range years {
				if year.Year != tc.open[i] || year.State != "OPEN" || year.OpenedAt == "" {
					t.Fatalf("years %+v, want %v", years, tc.open)
				}
			}
			if n := e.query(`SELECT count(*) FROM audit_log WHERE action = 'YEAR_OPENED' AND detail = 'CREATED' AND sub = 'sub-setup'`); n != int64(len(tc.open)) {
				t.Fatalf("audit rows %v", n)
			}
		})
	}
}

func noon(day string) time.Time {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return d.Add(11 * time.Hour)
}
