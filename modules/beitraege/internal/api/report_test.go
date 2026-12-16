package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/beitraege/internal/printout"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

func reportRoleCases() []roleCase {
	static := func(target string) func(*env, *http.Cookie) (string, any) {
		return func(*env, *http.Cookie) (string, any) { return target, nil }
	}
	return []roleCase{
		{"GET", "/api/department-report", static("/api/department-report?within=2027"), 200},
		{"GET", "/api/department-report/csv", static("/api/department-report/csv?within=2027&lang=de"), 200},
		{"GET", "/api/department-report/print", static("/api/department-report/print?within=2027&lang=en"), 200},
	}
}

// goneDepartment is a department the core no longer knows.
const goneDepartment = "0f3c9a7e-1111-4000-8000-000000000000"

// insertReportCharge writes a charge of member for feeA in dep and
// period, as the charge run would.
func (e *env) insertReportCharge(id, member, dep, period string, cents int64) {
	e.t.Helper()
	e.exec(`INSERT INTO charges (id, member, fee_type_id, department_id, period, revision, due_on, base_cents, amount_cents, created_at, retain_until)
		VALUES (?, ?, ?, ?, ?, 1, '2027-01-31', ?, ?, '2027-01-02T00:00:00.000Z', '2035-12-31')`, id, member, feeA, dep, period, cents, cents)
}

// TestDepartmentReportAPI: the sums of the charge run of 2027 with a
// payment, named by the core; a department the core does not know keeps
// its ID; CSV and page in both languages. No pseudonym, name, IBAN or
// mandate reference in any answer or in the log.
func TestDepartmentReportAPI(t *testing.T) {
	e, kasse := collectionEnv(t, "")
	e.core.SetClubName("TSV Musterstadt e. V.")
	e.pay(kasse, e.current(kasse, anna, "2027").ID, 5000)
	e.insertReportCharge("charge-gone", ben, goneDepartment, "2027-Q2", 3000)
	reader := e.signIn("sub-reader", RightRead)
	start := len(e.logs.String())

	w := e.do(reader, "GET", "/api/department-report?within=2027", nil)
	mustStatus(t, w, http.StatusOK)
	r := decodeBody[store.DepartmentReport](t, w)
	if r.Within != "2027" || len(r.Departments) != 2 || r.Total.Members != 4 || r.Total.ChargedCents != 51000 || r.Total.PaidCents != 5000 ||
		r.Total.OpenCents != 46000 {
		t.Fatalf("report %s", w.Body.String())
	}
	fb, gone := r.Departments[0], r.Departments[1]
	if fb.DepartmentID != "dep-1" || fb.DepartmentName == nil || *fb.DepartmentName != "Fußball" || len(fb.Rows) != 1 ||
		*fb.Rows[0].FeeTypeName != "Beitragsart 0" || fb.Total.Members != 4 || fb.Total.OpenCents != 43000 {
		t.Fatalf("Fußball %+v", fb)
	}
	if gone.DepartmentID != goneDepartment || gone.DepartmentName != nil || gone.Total.Members != 1 || gone.Total.ChargedCents != 3000 {
		t.Fatalf("gone %+v", gone)
	}
	if !strings.Contains(w.Body.String(), `"department_name":null`) {
		t.Fatalf("null name %s", w.Body.String())
	}

	csvDe := e.do(reader, "GET", "/api/department-report/csv?within=2027&lang=de", nil)
	mustStatus(t, csvDe, http.StatusOK)
	if csvDe.Header().Get("Content-Disposition") != "attachment; filename=abrechnung-abteilungen-2027.csv" ||
		!strings.Contains(csvDe.Body.String(), "Unbekannte Abteilung (0f3c9a7e);Summe;1;30,00;") ||
		!strings.HasSuffix(csvDe.Body.String(), "Gesamt;;4;510,00;50,00;0,00;0;0,00;0,00;50,00;460,00;0,00\r\n") {
		t.Fatalf("csv %v %q", csvDe.Header(), csvDe.Body.String())
	}
	csvEn := e.do(reader, "GET", "/api/department-report/csv?within=2027-Q2&lang=en", nil)
	if csvEn.Header().Get("Content-Disposition") != "attachment; filename=department-report-2027-Q2.csv" ||
		!strings.HasSuffix(csvEn.Body.String(), "Grand total,,1,30.00,0.00,0.00,0,0.00,0.00,0.00,30.00,0.00\r\n") {
		t.Fatalf("csv en %v %q", csvEn.Header(), csvEn.Body.String())
	}
	page := e.do(reader, "GET", "/api/department-report/print?within=2027&lang=de", nil)
	mustStatus(t, page, http.StatusOK)
	if page.Header().Get("Content-Security-Policy") != printout.CSP || page.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("headers %v", page.Header())
	}
	for _, want := range []string{"TSV Musterstadt e. V.", "Fußball", "Beitragsart 0", "Unbekannte Abteilung (0f3c9a7e)", "460,00 €", "Wenige Mitglieder"} {
		if !strings.Contains(page.Body.String(), want) {
			t.Errorf("page lacks %q", want)
		}
	}

	answers := []string{w.Body.String(), csvDe.Body.String(), csvEn.Body.String(), page.Body.String(), e.logs.String()[start:],
		e.do(reader, "GET", "/api/department-report/print?within=2027-Q2&lang=en", nil).Body.String()}
	for _, secret := range []string{anna, ben, cleo, dora, "Vorname", "Nachname", "Hildegard", "Kontoinhaberin", ibanDE, ibanAT,
		"VFL-", "sub-member", "sub-kasse"} {
		for i, a := range answers {
			if strings.Contains(a, secret) {
				t.Errorf("answer %d holds %q", i, secret)
			}
		}
	}
}

// TestDepartmentReportWithoutCore: without the core and its cache the
// report still answers, the names null; CSV and page name the department
// by the start of its ID.
func TestDepartmentReportWithoutCore(t *testing.T) {
	e := newEnv(t)
	e.insertReportCharge("charge-1", anna, "dep-1", "2027", 12000)
	e.core.SetStatus(http.StatusInternalServerError)
	reader := e.signIn("sub-reader", RightRead)
	w := e.do(reader, "GET", "/api/department-report?within=2027", nil)
	mustStatus(t, w, http.StatusOK)
	r := decodeBody[store.DepartmentReport](t, w)
	if len(r.Departments) != 1 || r.Departments[0].DepartmentName != nil || r.Departments[0].Rows[0].FeeTypeName != nil || r.Total.OpenCents != 12000 {
		t.Fatalf("report %s", w.Body.String())
	}
	if body := e.do(reader, "GET", "/api/department-report/csv?within=2027&lang=de", nil).Body.String(); !strings.Contains(body,
		"Unbekannte Abteilung (dep-1);Unbekannte Beitragsart (e02d6a10);1;120,00;") {
		t.Fatalf("csv %q", body)
	}
	if body := e.do(reader, "GET", "/api/department-report/print?within=2027&lang=en", nil).Body.String(); !strings.Contains(body,
		"Unknown department (dep-1)") {
		t.Fatalf("page %s", body)
	}
	// Without the back channel at all, the same.
	e.withoutDirectory()
	mustStatus(t, e.do(reader, "GET", "/api/department-report/print?within=2027&lang=de", nil), http.StatusOK)
}

// TestDepartmentReportInvalid: a wrong or repeated within or lang is
// 400 invalid with the field; a period without charges 200 with no rows
// and zero sums.
func TestDepartmentReportInvalid(t *testing.T) {
	e := newEnv(t)
	reader := e.signIn("sub-reader", RightRead)
	for _, tc := range []struct{ target, field string }{
		{"/api/department-report", "within"},
		{"/api/department-report?within=2027-H3", "within"},
		{"/api/department-report?within=27", "within"},
		{"/api/department-report?within=2027&within=2028", "within"},
		{"/api/department-report/csv?within=x&lang=de", "within"},
		{"/api/department-report/csv?within=2027", "lang"},
		{"/api/department-report/csv?within=2027&lang=fr", "lang"},
		{"/api/department-report/print?within=2027&lang=de&lang=en", "lang"},
	} {
		w := e.do(reader, "GET", tc.target, nil)
		got := decodeBody[map[string]string](t, w)
		if w.Code != http.StatusBadRequest || got["error"] != "invalid" || got["field"] != tc.field {
			t.Errorf("%s: %d %v", tc.target, w.Code, got)
		}
	}
	w := e.do(reader, "GET", "/api/department-report?within=2030-07", nil)
	mustStatus(t, w, http.StatusOK)
	if r := decodeBody[store.DepartmentReport](t, w); r.Departments == nil || len(r.Departments) != 0 || r.Total != (store.ReportSums{}) ||
		!strings.Contains(w.Body.String(), `"departments":[]`) {
		t.Fatalf("empty %s", w.Body.String())
	}
}
