package api

import (
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// TestExemptions: create, list newest first, delete, the audit log
// without contents, 404 (AK 7).
func TestExemptions(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	reader := e.signIn("sub-reader", RightRead)
	w := e.do(setup, "POST", "/api/exemptions", validExemption())
	mustStatus(t, w, http.StatusCreated)
	first := decodeBody[store.Exemption](t, w)
	if len(first.ID) != 36 || first.Kind != "FREISTELLUNG" || first.IssuedOn != "2021-03-15" || *first.PeriodTo != 2019 || first.Purposes[0] != "Förderung des Sports" {
		t.Fatalf("%s", w.Body.String())
	}
	newer := maps.Clone(validExemption())
	newer["kind"], newer["issued_on"], newer["period_to"] = "FESTSTELLUNG_60A", "2026-11-24", nil
	newer["purposes"] = []string{"  Förderung der Jugendhilfe ", "Sport"}
	second := decodeBody[store.Exemption](t, e.do(setup, "POST", "/api/exemptions", newer))
	if second.PeriodTo != nil || second.Purposes[0] != "Förderung der Jugendhilfe" {
		t.Fatalf("%+v", second)
	}
	list := decodeBody[[]store.Exemption](t, e.do(reader, "GET", "/api/exemptions", nil))
	if len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("%+v", list)
	}
	mustStatus(t, e.do(setup, "DELETE", "/api/exemptions/"+second.ID, nil), http.StatusNoContent)
	wantError(t, e.do(setup, "DELETE", "/api/exemptions/"+second.ID, nil), http.StatusNotFound, "not_found")
	wantError(t, e.do(setup, "DELETE", "/api/exemptions/unknown", nil), http.StatusNotFound, "not_found")
	if list := decodeBody[[]store.Exemption](t, e.do(reader, "GET", "/api/exemptions", nil)); len(list) != 1 {
		t.Fatalf("%+v", list)
	}
	// The clock stands still, so the rows are compared as a set.
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'EXEMPTION_CHANGED'`); n != int64(3) {
		t.Fatalf("%v audit rows", n)
	}
	for _, row := range [][2]string{{first.ID, "CREATED"}, {second.ID, "CREATED"}, {second.ID, "DELETED"}} {
		if n := e.query(`SELECT count(*) FROM audit WHERE action = 'EXEMPTION_CHANGED' AND object_id = ? AND detail = ? AND sub = 'sub-setup'`, row[0], row[1]); n != int64(1) {
			t.Errorf("audit row %v: %v", row, n)
		}
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE detail GLOB '*Sport*' OR object_id GLOB '*Finanzamt*'`); n != int64(0) {
		t.Fatal("audit holds contents")
	}
}

// TestExemptionInvalid: every field that breaks a rule is 400 invalid and
// writes nothing (AK 7).
func TestExemptionInvalid(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	many := make([]string, 21)
	for i := range many {
		many[i] = "Zweck"
	}
	for _, tc := range []struct {
		name  string
		field string
		value any
	}{
		{"kind unknown", "kind", "SPENDE"},
		{"kind lower case", "kind", "freistellung"},
		{"kind missing", "kind", "<delete>"},
		{"office empty", "office", ""},
		{"office too long", "office", strings.Repeat("x", 101)},
		{"office control", "office", "Amt\tSüd"},
		{"office bidi override", "office", "Amt \u202eSüd"},
		{"purpose zero width joiner", "purposes", []string{"Sport\u200d"}},
		{"issued_on tomorrow", "issued_on", "2026-11-25"},
		{"issued_on not a day", "issued_on", "2026-02-30"},
		{"issued_on form", "issued_on", "15.03.2021"},
		{"issued_on missing", "issued_on", "<delete>"},
		{"issued_on too old", "issued_on", "1899-12-31"},
		{"period_to after the year", "period_to", 2022},
		{"period_to too small", "period_to", 1899},
		{"period_to text", "period_to", "2019"},
		{"purposes missing", "purposes", "<delete>"},
		{"purposes empty", "purposes", []string{}},
		{"purposes 21", "purposes", many},
		{"purpose empty", "purposes", []string{"Sport", " "}},
		{"purpose too long", "purposes", []string{strings.Repeat("x", 201)}},
		{"unknown field", "created_by_sub", "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := maps.Clone(validExemption())
			if tc.value == "<delete>" {
				delete(body, tc.field)
			} else {
				body[tc.field] = tc.value
			}
			wantError(t, e.do(setup, "POST", "/api/exemptions", body), http.StatusBadRequest, "invalid")
		})
	}
	if n := e.query(`SELECT count(*) FROM exemptions`); n != int64(0) {
		t.Fatalf("%v notices", n)
	}
	if n := e.query(`SELECT count(*) FROM audit`); n != int64(0) {
		t.Fatalf("%v audit rows", n)
	}
	// Today itself is fine, in Berlin: 23:30 UTC on the 24th is the 25th.
	ok := maps.Clone(validExemption())
	ok["issued_on"], ok["period_to"] = "2026-11-25", 2026
	e.now = e.now.Add(12*time.Hour + 30*time.Minute)
	mustStatus(t, e.do(setup, "POST", "/api/exemptions", ok), http.StatusCreated)
}

type statusBody struct {
	State      string  `json:"state"`
	ValidUntil *string `json:"valid_until"`
	WarnFrom   *string `json:"warn_from"`
	BasisID    *string `json:"basis_id"`
}

// TestExemptionStatus: GET /api/exemptions/status for a fixed today, the
// cases of R3 (AK 9).
func TestExemptionStatus(t *testing.T) {
	type notice struct{ kind, issued string }
	for _, tc := range []struct {
		name               string
		notices            []notice
		today              string
		state, until, warn string
		basis              int // index of notices, -1 none
	}{
		{"missing", nil, "2026-11-24", "missing", "", "", -1},
		{"ok", []notice{{"FREISTELLUNG", "2024-02-29"}}, "2026-11-24", "ok", "2029-02-28", "2028-08-28", 0},
		{"expiring last day", []notice{{"FREISTELLUNG", "2021-03-15"}}, "2026-03-15", "expiring", "2026-03-15", "2025-09-15", 0},
		{"expired day after", []notice{{"ANLAGE_KST", "2021-03-15"}}, "2026-03-16", "expired", "2026-03-15", "2025-09-15", 0},
		{"Feststellung only", []notice{{"FESTSTELLUNG_60A", "2023-05-10"}}, "2026-11-24", "expiring", "2026-12-31", "2026-06-30", 0},
		{"no revival", []notice{{"FREISTELLUNG", "2021-03-15"}, {"FESTSTELLUNG_60A", "2025-01-10"}}, "2026-03-16", "expired", "2026-03-15", "2025-09-15", 0},
		{"newest Freistellung", []notice{{"FREISTELLUNG", "2019-03-15"}, {"FREISTELLUNG", "2024-02-29"}}, "2026-03-16", "ok", "2029-02-28", "2028-08-28", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, "2026-11-24")
			setup := e.signIn("sub-setup", RightRead, RightSetup)
			var ids []string
			for _, n := range tc.notices {
				body := maps.Clone(validExemption())
				body["kind"], body["issued_on"], body["period_to"] = n.kind, n.issued, nil
				ids = append(ids, decodeBody[store.Exemption](t, e.do(setup, "POST", "/api/exemptions", body)).ID)
			}
			e.setToday(tc.today)
			got := decodeBody[statusBody](t, e.do(setup, "GET", "/api/exemptions/status", nil))
			str := func(p *string) string {
				if p == nil {
					return ""
				}
				return *p
			}
			basis := ""
			if tc.basis >= 0 {
				basis = ids[tc.basis]
			}
			if got.State != tc.state || str(got.ValidUntil) != tc.until || str(got.WarnFrom) != tc.warn || str(got.BasisID) != basis {
				t.Fatalf("%+v", got)
			}
		})
	}
}
