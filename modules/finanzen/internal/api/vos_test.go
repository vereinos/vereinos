package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

// setUp has sub-kasse save the settings, open 2026, create an account and
// set its opening balance.
func (e *env) setUp() (*http.Cookie, store.Account) {
	e.t.Helper()
	kasse := e.signIn("sub-kasse", allRights...)
	mustStatus(e.t, e.do(kasse, "PUT", "/api/settings", map[string]any{"notify_role": "kassenwart", "small_business": true}), http.StatusOK)
	e.openYears(kasse, 2026, 2026)
	a := e.createAccount(kasse, bank())
	mustStatus(e.t, e.do(kasse, "PUT", "/api/accounts/"+a.ID+"/opening/2026", map[string]any{"amount_cents": 987654}), http.StatusOK)
	mustStatus(e.t, e.do(kasse, "PATCH", "/api/accounts/"+a.ID, map[string]any{"active": false}), http.StatusOK)
	return kasse, a
}

// TestConformance: sub-kasse has data in every *_by_sub column; its rows
// of audit_log stay after the erasure (AK 11).
func TestConformance(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	e.setUp()
	call := func(method, target string) *http.Response { return e.vosCall(method, target).Result() }
	raw := func(method, target, authorization string) *http.Response {
		r := httptest.NewRequest(method, target, nil)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		return e.serve(r).Result()
	}
	conformtest.Run(t, call, conformtest.Options{
		ModuleID: moduleID, Subject: "sub-kasse", UnknownSubject: "never-seen",
		Retained:         []string{"audit_log"},
		RetainedData:     map[string][]string{"audit_log": {"audit_log"}},
		RequireRecordsV2: true, Raw: raw, Issuer: issuer, Kid: e.core.Key().Kid,
	})
}

type exportDoc[T any] struct {
	Contract    string `json:"contract"`
	Module      string `json:"module"`
	SubjectKind string `json:"subject_kind"`
	Data        T      `json:"data"`
}

// TestAccountExportErase: export names the *_by_sub references and the
// audit rows of the account, without amounts, names or IBAN digits; erase
// clears every *_by_sub column, keeps audit_log.sub and ends the sessions
// (AK 11).
func TestAccountExportErase(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	kasse, a := e.setUp()
	w := e.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.Export, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	doc := decodeBody[exportDoc[store.AccountExport]](t, w)
	d := doc.Data
	if doc.SubjectKind != "account" || d.SettingsUpdatedAt == nil || len(d.YearsOpened) != 1 || d.YearsOpened[0] != 2026 ||
		len(d.AccountsCreated) != 1 || d.AccountsCreated[0] != (store.AccountRef{ID: a.ID, Code: "B"}) ||
		len(d.OpeningsSet) != 1 || d.OpeningsSet[0].AccountID != a.ID || d.OpeningsSet[0].Year != 2026 || len(d.AuditLog) != 5 {
		t.Fatalf("export %s", w.Body.String())
	}
	// The random ID of the account (checked above) could hold a marker's digits.
	body := strings.ReplaceAll(w.Body.String(), a.ID, "<account>")
	for _, s := range []string{"987654", "Girokonto", "4711", "kassenwart"} {
		if strings.Contains(body, s) {
			t.Errorf("export holds %q", s)
		}
	}
	w = e.vosCall("POST", "/vos/erase?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.Erase, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.Body.String(), `"retained":["audit_log"]`) {
		t.Fatalf("erase %s", w.Body.String())
	}
	wantError(t, e.do(kasse, "GET", "/api/settings", nil), http.StatusUnauthorized, "unauthorized")
	for _, q := range []string{
		`SELECT count(*) FROM settings WHERE updated_by_sub IS NOT NULL`,
		`SELECT count(*) FROM fiscal_years WHERE opened_by_sub IS NOT NULL`,
		`SELECT count(*) FROM accounts WHERE created_by_sub IS NOT NULL`,
		`SELECT count(*) FROM opening_balances WHERE set_by_sub IS NOT NULL`,
	} {
		if n := e.query(q); n != int64(0) {
			t.Errorf("%s: %v", q, n)
		}
	}
	if n := e.query(`SELECT count(*) FROM audit_log WHERE sub = 'sub-kasse'`); n != int64(5) {
		t.Fatalf("audit rows %v", n)
	}
	// The data of the club stay.
	if n := e.query(`SELECT amount_cents FROM opening_balances`); n != int64(987654) {
		t.Fatalf("opening %v", n)
	}
	after := decodeBody[exportDoc[store.AccountExport]](t, e.vosCall("GET", "/vos/export?subject=sub-kasse"))
	if after.Data.SettingsUpdatedAt != nil || len(after.Data.YearsOpened)+len(after.Data.AccountsCreated)+len(after.Data.OpeningsSet) != 0 || len(after.Data.AuditLog) != 5 {
		t.Fatalf("after erase %+v", after.Data)
	}
	// An account without audit rows retains nothing.
	w = e.vosCall("POST", "/vos/erase?subject=never-seen")
	if !strings.Contains(w.Body.String(), `"retained":[]`) {
		t.Fatalf("erase %s", w.Body.String())
	}
}

// TestMember: the module has no data of members; export is empty, erase
// has nothing to do.
func TestMember(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	e.setUp()
	w := e.vosCall("GET", "/vos/export?subject=sub-kasse&subject_kind=member")
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.Export, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.Body.String(), `"subject_kind":"member","data":{}`) {
		t.Fatalf("export %s", w.Body.String())
	}
	w = e.vosCall("POST", "/vos/erase?subject=sub-kasse&subject_kind=member")
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.Erase, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.Body.String(), `"retained":[]`) || e.query(`SELECT count(*) FROM accounts WHERE created_by_sub = 'sub-kasse'`) != int64(1) {
		t.Fatalf("erase %s", w.Body.String())
	}
}

func TestVosErrors(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	for _, tc := range []struct {
		method, target string
		status         int
		code           string
	}{
		{"GET", "/vos/export", 400, "subject_required"},
		{"GET", "/vos/export?subject=a&subject=b", 400, "subject_required"},
		{"GET", "/vos/export?subject=a&subject_kind=group", 400, "invalid"},
		{"POST", "/vos/erase?subject=a&subject_kind=account&subject_kind=member", 400, "invalid"},
		{"POST", "/vos/export?subject=a", 405, "method_not_allowed"},
		{"GET", "/vos/erase?subject=a", 405, "method_not_allowed"},
		{"POST", "/vos/setup", 405, "method_not_allowed"},
		{"GET", "/vos/ledger", 404, "not_found"},
	} {
		wantError(t, e.vosCall(tc.method, tc.target), tc.status, tc.code)
	}
	w := e.vosCall("GET", "/vos/health")
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"status":"ok","version":"test"}` {
		t.Fatalf("health %d %s", w.Code, w.Body.String())
	}
	if w := e.serve(httptest.NewRequest("GET", "/vos/health", nil)); w.Code != http.StatusUnauthorized {
		t.Fatalf("health without token: %d", w.Code)
	}
	wantError(t, e.serve(httptest.NewRequest("GET", "/api/unknown", nil)), http.StatusNotFound, "not_found")
}

// TestLogs: writing, a refused role, export and erasure leave no subject,
// role name, account name, amount or IBAN digits in the log (AK 12).
func TestLogs(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	kasse, a := e.setUp()
	mustStatus(t, e.do(kasse, "PATCH", "/api/accounts/"+a.ID, map[string]any{"name": "Sparbuch Volksbank", "iban_last4": "9876", "active": true}), http.StatusOK)
	wantError(t, e.do(kasse, "PUT", "/api/settings", map[string]any{"notify_role": "jugendwart", "small_business": true}), http.StatusUnprocessableEntity, "unknown_role")
	wantError(t, e.do(kasse, "POST", "/api/accounts", map[string]any{"code": "B", "name": "Doppelkonto", "kind": "BANK"}), http.StatusConflict, "code_exists")
	wantError(t, e.do(kasse, "PUT", "/api/accounts/"+a.ID+"/opening/2027", map[string]any{"amount_cents": 555123}), http.StatusNotFound, "year_not_found")
	mustStatus(t, e.vosCall("GET", "/vos/export?subject=sub-kasse"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	e.core.SetRolesStatus(http.StatusInternalServerError)
	wantError(t, e.do(e.signIn("sub-two", allRights...), "PUT", "/api/settings", map[string]any{"notify_role": "vorstand", "small_business": true}),
		http.StatusServiceUnavailable, "core_unavailable")
	logs := e.logs.String()
	for _, want := range []string{`"msg":"erased"`, `"msg":"core unavailable"`, `"route":"/api/settings"`, `"route":"/api/accounts/{id}/opening/{year}"`} {
		if !strings.Contains(logs, want) {
			t.Errorf("log lacks %s:\n%s", want, logs)
		}
	}
	for _, secret := range []string{"sub-kasse", "sub-two", "kassenwart", "jugendwart", "vorstand", "Girokonto", "Sparkasse", "Sparbuch", "Volksbank",
		"Doppelkonto", "4711", "9876", "987654", "555123", a.ID} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestRecordsDocumented: docs/datenschutz/finanzen.md names every record of
// /vos/records, both state the periods of package retention, and the
// README names the legal points of R1-e (AK 11).
func TestRecordsDocumented(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	w := e.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.RecordsV2, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Records []struct {
			ID      string `json:"id"`
			Storage string `json:"storage"`
		} `json:"records"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..", "..", "..")
	text, err := os.ReadFile(filepath.Join(root, "docs", "datenschutz", "finanzen.md"))
	if err != nil {
		t.Fatal(err)
	}
	// Every record is a row of the table in the docs, and every row a
	// record.
	rows := map[string]bool{}
	for _, m := range regexp.MustCompile("(?m)^\\| `([a-z_]+)` \\|").FindAllStringSubmatch(string(text), -1) {
		rows[m[1]] = true
	}
	storages := map[string]bool{}
	for _, r := range doc.Records {
		storages[r.Storage] = true
		if !rows[r.ID] {
			t.Errorf("docs/datenschutz/finanzen.md has no row `%s`", r.ID)
		}
		delete(rows, r.ID)
	}
	for id := range rows {
		t.Errorf("docs/datenschutz/finanzen.md has a row `%s` that /vos/records lacks", id)
	}
	for _, table := range []string{"settings", "fiscal_years", "accounts", "opening_balances", "categories", "cost_centers", "audit_log", "memory"} {
		if !storages[table] {
			t.Errorf("/vos/records names no record in %s", table)
		}
	}
	body := w.Body.String()
	for _, want := range []string{
		fmt.Sprintf("%d Jahre nach dem Eintrag", retention.AuditYears), fmt.Sprintf("%d years after the entry", retention.AuditYears),
		fmt.Sprintf("%d Jahre nach dem Geschäftsjahr", retention.RecordYears), fmt.Sprintf("%d years after the fiscal year", retention.RecordYears),
		fmt.Sprintf("%d Tage nach Erledigung, spätestens %d Monate", retention.BankFieldsDays, retention.BankFieldsMonths),
		fmt.Sprintf("%d Jahr nach der Anfrage", retention.ApprovalYears), fmt.Sprintf("%d Jahr nach der Entscheidung", retention.IgnoredYears),
		fmt.Sprintf("sonst %d Tage", retention.DraftDays),
		"Finanzamt auf Anforderung", "Mitgliederversammlung erhält nur den Kassenbericht ohne Personen", `"authority"`,
		`"third_country_transfers":[]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/vos/records lacks %q", want)
		}
	}
	if strings.Contains(body, `"third_country_transfers":[{`) {
		t.Error("third country transfer")
	}
	for _, want := range []string{"## Prüfpunkt R1", fmt.Sprintf("**%d Jahre** (`audit_log`)", retention.AuditYears),
		fmt.Sprintf("**%d Jahre** ab Ende des Geschäftsjahres", retention.RecordYears),
		fmt.Sprintf("**%d Tage**", retention.BankFieldsDays), fmt.Sprintf("**%d Monate**", retention.BankFieldsMonths),
		fmt.Sprintf("**%d Tage** nach dem Speichern", retention.DraftDays), "`internal/retention`", "Finanzamt", "Mitgliederversammlung", "## Prüfpunkt R5", "R5-d"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("docs/datenschutz/finanzen.md lacks %q", want)
		}
	}
	readme, err := os.ReadFile(filepath.Join(root, "modules", "finanzen", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Oberfläche", "§ 63 Abs. 3 AO", "Buchführungspflicht nach § 141 AO erst über dessen Grenzen – Steuerberatung fragen",
		"Vorhaben, keine Personen", "core.departments.read", "#prüfpunkt-r5"} {
		if !strings.Contains(string(readme), want) {
			t.Errorf("README lacks %q", want)
		}
	}
}
