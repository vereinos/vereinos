package api

import (
	"bytes"
	"flag"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/printout"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

var update = flag.Bool("update", false, "rewrite the golden files of the pages to print")

// creditorDE is the example creditor identifier of the Bundesbank.
const creditorDE = "DE98ZZZ09999999999"

// makeCreditorID returns the creditor identifier of country, business
// code and national identifier with its check digits.
func makeCreditorID(country, business, national string) string {
	var digits strings.Builder
	for _, c := range national + country + "00" {
		if c >= 'A' {
			fmt.Fprint(&digits, int(c-'A')+10)
		} else {
			digits.WriteRune(c)
		}
	}
	n, _ := new(big.Int).SetString(digits.String(), 10)
	return fmt.Sprintf("%s%02d%s%s", country, 98-new(big.Int).Mod(n, big.NewInt(97)).Int64(), business, national)
}

func creditorBody(id string) map[string]any {
	return map[string]any{"name": "TSV Beispielstadt e. V.", "address": "Am Sportplatz 1\n09111 Beispielstadt", "creditor_id": id,
		"iban": "DE02 1203 0000 0000 2020 51"}
}

// setCreditor gives the club the creditor data of creditorBody.
func (e *env) setCreditor(*http.Cookie) {
	e.t.Helper()
	c := e.signIn("sub-setup", RightRead, RightSetup)
	mustStatus(e.t, e.do(c, "PUT", "/api/settings/creditor", creditorBody(creditorDE)), http.StatusOK)
}

// auditCount counts the rows of the audit log with action and detail.
func (e *env) auditCount(action, detail string) int {
	e.t.Helper()
	e.exec(`SELECT 1`)
	var n int
	if err := e.db.QueryRow(`SELECT count(*) FROM audit WHERE action = ? AND detail IS ?`, action, detail).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// fileHolds reports whether the database files (with WAL) hold s.
func (e *env) fileHolds(s string) bool {
	e.t.Helper()
	for _, suffix := range []string{"", "-wal"} {
		b, err := os.ReadFile(e.path + suffix)
		if err != nil && !os.IsNotExist(err) {
			e.t.Fatal(err)
		}
		if bytes.Contains(b, []byte(s)) {
			return true
		}
	}
	return false
}

func TestCreditor(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	e.setPrefix(admin)
	active := e.mandate(admin, mandateBody(ibanDE, nil, anna))
	revoked := e.mandate(admin, mandateBody(ibanAT, nil, ben))
	mustStatus(t, e.do(admin, "POST", "/api/mandates/"+revoked.ID+"/revoke", map[string]any{"on": "2026-02-01"}), http.StatusOK)

	for name, body := range map[string]map[string]any{
		"check digits":    creditorBody("DE97ZZZ09999999999"),
		"length":          creditorBody("DE98ZZZ0999999999"),
		"special":         creditorBody("DE98ZZZ0999999999-"),
		"iban":            func() map[string]any { b := creditorBody(creditorDE); b["iban"] = "DE02120300000000202052"; return b }(),
		"name missing":    func() map[string]any { b := creditorBody(creditorDE); delete(b, "name"); return b }(),
		"name too long":   func() map[string]any { b := creditorBody(creditorDE); b["name"] = strings.Repeat("a", 71); return b }(),
		"address 4 lines": func() map[string]any { b := creditorBody(creditorDE); b["address"] = "a\nb\nc\nd"; return b }(),
		"address empty":   func() map[string]any { b := creditorBody(creditorDE); b["address"] = ""; return b }(),
		"address tab":     func() map[string]any { b := creditorBody(creditorDE); b["address"] = "a\tb"; return b }(),
		"unknown field":   func() map[string]any { b := creditorBody(creditorDE); b["bic"] = "X"; return b }(),
	} {
		w := e.do(admin, "PUT", "/api/settings/creditor", body)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"invalid"`) || strings.Contains(w.Body.String(), "0999") {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	if e.auditCount(store.AuditCreditorChanged, "CREATED")+e.auditCount(store.AuditCreditorChanged, "CHANGED") != 0 {
		t.Fatal("refusals wrote the audit log")
	}

	w := e.do(admin, "PUT", "/api/settings/creditor", creditorBody("de98 zzz0 9999 9999 99"))
	mustStatus(t, w, http.StatusOK)
	type settingsOut struct {
		store.Settings
		Creditor *store.CreditorView `json:"creditor"`
	}
	got := decodeBody[settingsOut](t, e.do(admin, "GET", "/api/settings", nil))
	if c := got.Creditor; c == nil || c.IBAN != "DE02 •••• 2051" || c.CreditorID != creditorDE || c.Name != "TSV Beispielstadt e. V." ||
		c.Address != "Am Sportplatz 1\n09111 Beispielstadt" || c.ChangedAt == "" || *got.MandatePrefix != "VFL" {
		t.Fatalf("settings %+v", got)
	}
	// PUT /api/settings leaves the creditor alone.
	mustStatus(t, e.do(admin, "PUT", "/api/settings", map[string]any{"proration": "FULL", "lead_days": 2, "prenotice_days": 14, "mandate_prefix": "VFL"}), http.StatusOK)
	if got := decodeBody[settingsOut](t, e.do(admin, "GET", "/api/settings", nil)); got.Creditor == nil || got.Proration != "FULL" {
		t.Fatalf("settings after PUT %+v", got)
	}
	if strings.Contains(e.do(admin, "GET", "/api/settings", nil).Body.String(), "DE02120300000000202051") {
		t.Fatal("GET /api/settings holds the IBAN")
	}
	amend := func(id string) *string {
		t.Helper()
		e.exec(`SELECT 1`)
		var old *string
		if err := e.db.QueryRow(`SELECT amend_old_creditor_id FROM mandates WHERE id = ?`, id).Scan(&old); err != nil {
			t.Fatal(err)
		}
		return old
	}
	if amend(active.ID) != nil {
		t.Fatal("first creditor marks mandates")
	}
	second := makeCreditorID("DE", "ZZZ", "01234567890")
	mustStatus(t, e.do(admin, "PUT", "/api/settings/creditor", creditorBody(second)), http.StatusOK)
	mustStatus(t, e.do(admin, "PUT", "/api/settings/creditor", creditorBody(makeCreditorID("DE", "ZZZ", "05555555555"))), http.StatusOK)
	if old := amend(active.ID); old == nil || *old != creditorDE {
		t.Fatalf("amend_old_creditor_id %v", old)
	}
	if amend(revoked.ID) != nil {
		t.Fatal("ended mandate marked")
	}
	if m := decodeBody[store.Mandate](t, e.do(admin, "GET", "/api/mandates/"+active.ID, nil)); !m.AmendPending {
		t.Fatalf("amend_pending %+v", m)
	}
	if n := e.auditCount(store.AuditCreditorChanged, "CREATED"); n != 1 {
		t.Errorf("CREATED %d", n)
	}
	if n := e.auditCount(store.AuditCreditorChanged, "CHANGED"); n != 2 {
		t.Errorf("CHANGED %d", n)
	}
	if n := e.auditCount(store.AuditMandateChanged, "CREDITOR"); n != 1 {
		t.Errorf("MANDATE_CHANGED CREDITOR %d", n)
	}
	e.close()
	if e.fileHolds("DE02120300000000202051") || e.fileHolds(ibanDE) {
		t.Fatal("an IBAN in clear in the database file")
	}
}

func TestPatchMandate(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	e.setPrefix(admin)
	m := e.mandate(admin, mandateBody(ibanDE, nil, anna))
	other := e.mandate(admin, mandateBody(ibanAT, nil, ben))
	type amendRow struct {
		smnda   int
		changed *string
		old     []byte
		enc     []byte
	}
	row := func() amendRow {
		t.Helper()
		e.exec(`SELECT 1`)
		var r amendRow
		if err := e.db.QueryRow(`SELECT amend_smnda, iban_changed_on, old_iban_enc, iban_enc FROM mandates WHERE id = ?`, m.ID).
			Scan(&r.smnda, &r.changed, &r.old, &r.enc); err != nil {
			t.Fatal(err)
		}
		return r
	}
	for name, body := range map[string]any{
		"nothing":   map[string]any{},
		"checksum":  map[string]any{"iban": "DE89370400440532013001"},
		"name tab":  map[string]any{"holder_name": "a\tb"},
		"name null": map[string]any{"holder_name": nil},
		"unknown":   map[string]any{"bic": "X"},
	} {
		if w := e.do(admin, "PATCH", "/api/mandates/"+m.ID, body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	got := decodeBody[store.Mandate](t, e.do(admin, "PATCH", "/api/mandates/"+m.ID, map[string]any{"holder_name": "Hilde Neu"}))
	if got.HolderName != "Hilde Neu" || got.AmendPending || row().smnda != 0 || row().old != nil {
		t.Fatalf("after name %+v %+v", got, row())
	}
	if e.auditCount(store.AuditMandateChanged, "NAME") != 1 {
		t.Fatal("no NAME row")
	}
	// The same IBAN is no change.
	mustStatus(t, e.do(admin, "PATCH", "/api/mandates/"+m.ID, map[string]any{"iban": "de89 3704 0044 0532 0130 00"}), http.StatusOK)
	if row().smnda != 0 {
		t.Fatal("same IBAN marked SMNDA")
	}
	w := e.do(admin, "PATCH", "/api/mandates/"+m.ID, map[string]any{"iban": ibanAT})
	if w.Code != http.StatusConflict || strings.TrimSpace(w.Body.String()) != `{"error":"iban_exists","reference":"`+other.Reference+`"}` {
		t.Fatalf("duplicate %d %s", w.Code, w.Body.String())
	}
	second := makeIBAN("DE", "500105175407324931")
	got = decodeBody[store.Mandate](t, e.do(admin, "PATCH", "/api/mandates/"+m.ID, map[string]any{"iban": second}))
	first := row()
	today := e.store.Today().Format(time.DateOnly)
	if !got.AmendPending || got.IBANChangedOn == nil || *got.IBANChangedOn != today || got.IBAN != second[:4]+" •••• "+second[len(second)-4:] ||
		first.smnda != 1 || first.old == nil {
		t.Fatalf("after IBAN %+v %+v", got, first)
	}
	keys := dataKey(t, 1)
	if old, err := keys.OpenOld(m.ID, first.old); err != nil || old != ibanDE {
		t.Fatalf("old IBAN %q %v", old, err)
	}
	if _, err := keys.Open(m.ID, first.old); err == nil {
		t.Fatal("old IBAN opens as the current one")
	}
	if cur, err := keys.Open(m.ID, first.enc); err != nil || cur != second {
		t.Fatalf("current IBAN %q %v", cur, err)
	}
	third := makeIBAN("DE", "500105175407324932")
	mustStatus(t, e.do(admin, "PATCH", "/api/mandates/"+m.ID, map[string]any{"iban": third, "holder_name": "Hilde Dritte"}), http.StatusOK)
	if old, err := keys.OpenOld(m.ID, row().old); err != nil || old != ibanDE {
		t.Fatalf("second change moved the old IBAN: %q %v", old, err)
	}
	if e.auditCount(store.AuditMandateChanged, "IBAN") != 2 || e.auditCount(store.AuditMandateChanged, "NAME") != 2 {
		t.Fatal("audit rows")
	}
	// The ended mandate of a duplicate allows it.
	mustStatus(t, e.do(admin, "POST", "/api/mandates/"+other.ID+"/revoke", map[string]any{"on": today}), http.StatusOK)
	mustStatus(t, e.do(admin, "PATCH", "/api/mandates/"+m.ID, map[string]any{"iban": ibanAT}), http.StatusOK)
	wantError(t, e.do(admin, "PATCH", "/api/mandates/"+other.ID, map[string]any{"holder_name": "x"}), http.StatusConflict, "mandate_ended")
	wantError(t, e.do(admin, "PATCH", "/api/mandates/none", map[string]any{"holder_name": "x"}), http.StatusNotFound, "not_found")
	wantError(t, e.do(admin, "PATCH", "/api/mandates/"+m.ID, nil), http.StatusUnsupportedMediaType, "unsupported_media_type")
}

func TestRevokeMandate(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	e.setPrefix(admin)
	m := e.mandate(admin, mandateBody(ibanDE, nil, anna, ben))
	today := e.store.Today()
	for _, on := range []any{"2026-01-14", today.AddDate(0, 0, 1).Format(time.DateOnly), "2026-02-30", nil, 7} {
		wantError(t, e.do(admin, "POST", "/api/mandates/"+m.ID+"/revoke", map[string]any{"on": on}), http.StatusBadRequest, "invalid")
	}
	e.exec(`UPDATE mandates SET last_collected_on = '2026-01-20' WHERE id = ?`, m.ID)
	got := decodeBody[store.Mandate](t, e.do(admin, "POST", "/api/mandates/"+m.ID+"/revoke", map[string]any{"on": "2026-01-15"}))
	if got.Status != "REVOKED" || got.EndedOn == nil || *got.EndedOn != "2026-01-15" || got.ExpiresOn != nil ||
		fmt.Sprint(got.Payers) != fmt.Sprint([]string{anna, ben}) {
		t.Fatalf("revoked %+v", got)
	}
	var retain string
	if err := e.db.QueryRow(`SELECT retain_until FROM mandates WHERE id = ?`, m.ID).Scan(&retain); err != nil {
		t.Fatal(err)
	}
	last, ended := time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	if retain != store.MandateRetainUntil(&last, &ended) {
		t.Fatalf("retain_until %s", retain)
	}
	for _, p := range decodeBody[[]store.Payer](t, e.do(admin, "GET", "/api/payers", nil)) {
		if p.MandateID == nil || *p.MandateID != m.ID {
			t.Errorf("payer lost the mandate %+v", p)
		}
	}
	wantError(t, e.do(admin, "PUT", "/api/mandates/"+m.ID+"/payers", map[string]any{"members": []string{anna}}), http.StatusConflict, "mandate_ended")
	wantError(t, e.do(admin, "POST", "/api/mandates/"+m.ID+"/revoke", map[string]any{"on": "2026-01-15"}), http.StatusConflict, "mandate_ended")
	wantError(t, e.do(admin, "POST", "/api/mandates/none/revoke", map[string]any{"on": "2026-01-15"}), http.StatusNotFound, "not_found")
	if e.auditCount(store.AuditMandateChanged, "REVOKED") != 1 {
		t.Fatal("no REVOKED row")
	}
	// The same IBAN again, without allow_duplicate.
	again := e.mandate(admin, mandateBody(ibanDE, nil, cleo))
	if again.Status != "ACTIVE" {
		t.Fatalf("new mandate %+v", again)
	}
}

// formEnv is a club on 2027-05-10 with a creditor, a yearly and a
// quarterly fee, Anna and Ben paying through the mandate of Hildegard
// (no member) and Cleo through her own.
func formEnv(t *testing.T) (*env, *http.Cookie, store.Mandate, store.Mandate) {
	t.Helper()
	now := time.Date(2027, 5, 10, 8, 0, 0, 0, time.UTC)
	e := newEnv(t, store.Options{Now: func() time.Time { return now }})
	admin := e.signIn("sub-kasse", allRights...)
	e.setPrefix(admin)
	e.setCreditor(admin)
	create(e, admin, "/api/fee-rates", map[string]any{"fee_type_id": feeA, "valid_from": "2020-01-01", "amount_cents": 12000, "period_kind": "YEAR", "due_offset_days": 30})
	create(e, admin, "/api/fee-rates", map[string]any{"fee_type_id": feeB, "valid_from": "2020-01-01", "amount_cents": 1550, "period_kind": "QUARTER", "due_offset_days": 14})
	e.core.SetMemberships(
		membership(anna, "dep-1", feeA, "2020-01-01"), membership(anna, "dep-1", feeB, "2020-01-01"),
		membership(ben, "dep-1", feeA, "2020-01-01"), membership(ben, "dep-1", feeB, "2020-01-01"),
		membership(cleo, "dep-1", feeA, "2020-01-01"))
	family := e.mandate(admin, mandateBody(ibanDE, nil, anna, ben))
	own := e.mandate(admin, mandateBody(ibanAT, cleo, cleo))
	return e, admin, family, own
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs (go test -run %s -update):\n%s", name, t.Name(), got)
	}
}

func TestMandateForm(t *testing.T) {
	e, kasse, family, own := formEnv(t)
	for _, lang := range []string{"de", "en"} {
		w := e.do(kasse, "POST", "/api/mandates/"+family.ID+"/form", map[string]any{"lang": lang})
		mustStatus(t, w, http.StatusOK)
		h := w.Header()
		if h.Get("Content-Type") != "text/html; charset=utf-8" || h.Get("Content-Security-Policy") != printout.CSP ||
			!strings.HasPrefix(printout.CSP, "default-src 'none'; ") || h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("headers %v", h)
		}
		golden(t, "form_"+lang+".html", w.Body.Bytes())
	}
	body := e.do(kasse, "POST", "/api/mandates/"+family.ID+"/form", map[string]any{"lang": "de"}).Body.String()
	for _, want := range []string{"DE98ZZZ09999999999", "TSV Beispielstadt e. V.", "Am Sportplatz 1", family.Reference, "Wiederkehrende Zahlung",
		"acht Wochen", "Hildegard Kontoinhaberin", "DE89 3704 0044 0532 0130 00", "Vorname0 Nachname", "Vorname1 Nachname",
		`<strong class="draft">Entwurf</strong>`, "Art. 14 DSGVO", "Beitragsart 0, 2028 für 2 Mitglieder", "Beitragsart 1, 3. Quartal 2027 für 2 Mitglieder",
		"Wenden Sie sich dafür an Ihre Bank.", "nennen Sie die Mandatsreferenz " + family.Reference, "Unterschrift", "15.07.2027", "31,00 €", "240,00 €"} {
		if !strings.Contains(body, want) {
			t.Errorf("form lacks %q", want)
		}
	}
	if strings.Contains(body, "<script") || strings.Contains(body, "<form") {
		t.Error("form has a script or a form")
	}
	mustStatus(t, e.do(kasse, "PATCH", "/api/mandates/"+own.ID, map[string]any{"holder_name": "<script>alert(1)</script>"}), http.StatusOK)
	ownBody := e.do(kasse, "POST", "/api/mandates/"+own.ID+"/form", map[string]any{"lang": "de"}).Body.String()
	if strings.Contains(ownBody, "<script") || !strings.Contains(ownBody, "&lt;script&gt;") {
		t.Errorf("holder name not escaped")
	}
	if strings.Contains(ownBody, "Art. 14") || !strings.Contains(ownBody, "Vorname2 Nachname") || strings.Contains(ownBody, "Vorname0") {
		t.Errorf("form of a member holder:\n%s", ownBody)
	}
	// One prenotice per due day, with its amount: printed three times
	// the same day, the latest replaces the others; one IBAN_SHOWN FORM
	// per print.
	pn := decodeBody[[]store.Prenotice](t, e.do(e.signIn("sub-reader", RightRead), "GET", "/api/mandates/"+family.ID+"/prenotices", nil))
	if len(pn) != 7 || pn[0].DueOn != "2027-07-15" || pn[0].AmountCents != 3100 || pn[0].Source != "FORM" {
		t.Fatalf("prenotices %+v", pn)
	}
	if n := e.auditCount(store.AuditIBANShown, "FORM"); n != 4 {
		t.Fatalf("IBAN_SHOWN FORM %d", n)
	}
	for _, body := range []any{map[string]any{"lang": "fr"}, map[string]any{}, map[string]any{"lang": "de", "x": 1}} {
		wantError(t, e.do(kasse, "POST", "/api/mandates/"+family.ID+"/form", body), http.StatusBadRequest, "invalid")
	}
	wantError(t, e.do(kasse, "POST", "/api/mandates/none/form", map[string]any{"lang": "de"}), http.StatusNotFound, "not_found")

	// The audit log fails: no page, no prenotices.
	before := e.count("prenotices")
	e.exec(`CREATE TRIGGER audit_fails BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT, 'disk full'); END`)
	w := e.do(kasse, "POST", "/api/mandates/"+family.ID+"/form", map[string]any{"lang": "de"})
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "DE89") || e.count("prenotices") != before {
		t.Fatalf("audit failed: %d %s", w.Code, w.Body.String())
	}
	e.exec(`DROP TRIGGER audit_fails`)
	mustStatus(t, e.do(kasse, "POST", "/api/mandates/"+own.ID+"/revoke", map[string]any{"on": "2027-05-10"}), http.StatusOK)
	wantError(t, e.do(kasse, "POST", "/api/mandates/"+own.ID+"/form", map[string]any{"lang": "de"}), http.StatusConflict, "mandate_ended")
}

// TestMandateFormEmpty: a mandate whose only member was erased has no
// members and no plan; both say so in words.
func TestMandateFormEmpty(t *testing.T) {
	e, kasse, _, _ := formEnv(t)
	m := e.mandate(kasse, mandateBody(makeIBAN("DE", "500105175407324931"), nil, dora))
	e.exec(`DELETE FROM payers WHERE mandate_id = ?`, m.ID)
	for _, lang := range []string{"de", "en"} {
		w := e.do(kasse, "POST", "/api/mandates/"+m.ID+"/form", map[string]any{"lang": lang})
		mustStatus(t, w, http.StatusOK)
		golden(t, "form_empty_"+lang+".html", w.Body.Bytes())
	}
	if e.count("prenotices") != 0 {
		t.Fatal("prenotices without a plan")
	}
}

func TestMandateFormNoCreditor(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	e.setPrefix(admin)
	m := e.mandate(admin, mandateBody(ibanDE, nil, anna))
	audit := e.count("audit")
	wantError(t, e.do(admin, "POST", "/api/mandates/"+m.ID+"/form", map[string]any{"lang": "de"}), http.StatusConflict, "creditor_missing")
	if e.count("audit") != audit || e.count("prenotices") != 0 {
		t.Fatal("rows written without a creditor")
	}
}

func TestHolderReport(t *testing.T) {
	e, kasse, family, _ := formEnv(t)
	mustStatus(t, e.do(kasse, "POST", "/api/mandates/"+family.ID+"/form", map[string]any{"lang": "de"}), http.StatusOK)
	second := makeIBAN("DE", "500105175407324931")
	mustStatus(t, e.do(kasse, "PATCH", "/api/mandates/"+family.ID, map[string]any{"iban": second}), http.StatusOK)
	e.exec(`UPDATE mandates SET last_collected_on = '2027-04-15' WHERE id = ?`, family.ID)
	for _, lang := range []string{"de", "en"} {
		w := e.do(kasse, "POST", "/api/mandates/"+family.ID+"/holder-report", map[string]any{"lang": lang})
		mustStatus(t, w, http.StatusOK)
		if w.Header().Get("Content-Security-Policy") != printout.CSP || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("headers %v", w.Header())
		}
		golden(t, "holder_report_"+lang+".html", w.Body.Bytes())
		body := w.Body.String()
		for _, want := range []string{"DE89 3704 0044 0532 0130 00", strings.TrimSpace(groupForTest(second)), family.Reference, "Hildegard Kontoinhaberin"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: report lacks %q", lang, want)
			}
		}
		for _, secret := range []string{anna, ben, "Vorname", "Nachname"} {
			if strings.Contains(body, secret) {
				t.Errorf("%s: report holds %q", lang, secret)
			}
		}
	}
	if n := e.auditCount(store.AuditIBANShown, "HOLDER_REPORT"); n != 2 {
		t.Fatalf("IBAN_SHOWN HOLDER_REPORT %d", n)
	}
	wantError(t, e.do(kasse, "POST", "/api/mandates/none/holder-report", map[string]any{"lang": "de"}), http.StatusNotFound, "not_found")
	// Another key: 409 without a page.
	e.close()
	other := newEnvAt(t, e.path, dataKey(t, 2))
	w := other.do(other.signIn("sub-kasse", allRights...), "POST", "/api/mandates/"+family.ID+"/holder-report", map[string]any{"lang": "de"})
	if w.Code != http.StatusConflict || strings.Contains(w.Body.String(), "<html") {
		t.Fatalf("another key %d %s", w.Code, w.Body.String())
	}
	wantError(t, w, http.StatusConflict, "key_changed")
}

func groupForTest(iban string) string {
	var b strings.Builder
	for i := 0; i < len(iban); i += 4 {
		b.WriteString(iban[i:min(i+4, len(iban))] + " ")
	}
	return b.String()
}

// TestB2bKeyStates: without a data key the new routes that need it
// answer 503 and write nothing.
func TestB2bKeyStates(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	e.setPrefix(admin)
	e.setCreditor(admin)
	m := e.mandate(admin, mandateBody(ibanDE, nil, anna))
	e.close()
	none := newEnvAt(t, e.path, nil)
	c := none.signIn("sub-admin", allRights...)
	audit := none.count("audit")
	for _, req := range []struct {
		method, target string
		body           any
	}{
		{"PUT", "/api/settings/creditor", creditorBody(creditorDE)},
		{"PATCH", "/api/mandates/" + m.ID, map[string]any{"holder_name": "x"}},
		{"POST", "/api/mandates/" + m.ID + "/revoke", map[string]any{"on": "2026-02-01"}},
		{"POST", "/api/mandates/" + m.ID + "/form", map[string]any{"lang": "de"}},
		{"POST", "/api/mandates/" + m.ID + "/holder-report", map[string]any{"lang": "de"}},
	} {
		wantError(t, none.do(c, req.method, req.target, req.body), http.StatusServiceUnavailable, "key_unavailable")
	}
	if none.count("audit") != audit || none.count("prenotices") != 0 {
		t.Fatal("rows written without a key")
	}
	mustStatus(t, none.do(c, "GET", "/api/mandates/"+m.ID+"/prenotices", nil), http.StatusOK)
}

// TestHeldHolderExport: the account holder erased by the core keeps a
// revoked mandate; their export lists it from mandate_holds with
// reference and ••••1234 only.
func TestHeldHolderExport(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	e.setPrefix(admin)
	m := e.mandate(admin, mandateBody(ibanDE, anna, anna))
	e.exec(`UPDATE mandates SET last_collected_on = date('now', '-1 month') WHERE id = ?`, m.ID)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+url.QueryEscape(anna)+"&subject_kind=member"), http.StatusOK)
	ex, body := e.memberExport(anna)
	if len(ex.Mandates) != 1 || ex.Mandates[0].Reference != m.Reference || ex.Mandates[0].IBAN != "••••3000" || !ex.Mandates[0].Held ||
		ex.Mandates[0].AccountHolder != nil {
		t.Fatalf("export %s", body)
	}
	if got := decodeBody[store.Mandate](t, e.do(admin, "GET", "/api/mandates/"+m.ID, nil)); got.Status != "REVOKED" {
		t.Fatalf("mandate %+v", got)
	}
}

// TestHolderExportPrenotices: the export of an account holder who is a
// member has the old IBAN and the pre-notifications.
func TestHolderExportPrenotices(t *testing.T) {
	e, kasse, _, own := formEnv(t)
	mustStatus(t, e.do(kasse, "POST", "/api/mandates/"+own.ID+"/form", map[string]any{"lang": "en"}), http.StatusOK)
	mustStatus(t, e.do(kasse, "PATCH", "/api/mandates/"+own.ID, map[string]any{"iban": makeIBAN("DE", "500105175407324931")}), http.StatusOK)
	ex, body := e.memberExport(cleo)
	h := ex.Mandates[0].AccountHolder
	if h == nil || h.OldIBAN == nil || *h.OldIBAN != ibanAT || h.IBANChangedOn == nil || len(h.Prenotices) == 0 || h.Prenotices[0].Source != "FORM" {
		t.Fatalf("export %s", body)
	}
}

// TestAccountB2b: the export of an account names the creditor change and
// the pre-notifications it wrote; erasing it clears both.
func TestAccountB2b(t *testing.T) {
	e, kasse, family, _ := formEnv(t)
	mustStatus(t, e.do(kasse, "PUT", "/api/settings/creditor", creditorBody(creditorDE)), http.StatusOK)
	mustStatus(t, e.do(kasse, "POST", "/api/mandates/"+family.ID+"/form", map[string]any{"lang": "de"}), http.StatusOK)
	doc := decodeBody[exportDoc[store.AccountExport]](t, e.vosCall("GET", "/vos/export?subject=sub-kasse"))
	if !doc.Data.CreditorChanged || len(doc.Data.PrenoticesCreated) != 7 || doc.Data.PrenoticesCreated[0].Reference != family.Reference {
		t.Fatalf("export %+v", doc.Data)
	}
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	e.exec(`SELECT 1`)
	var n int
	if err := e.db.QueryRow(`SELECT (SELECT count(*) FROM settings WHERE creditor_changed_by_sub IS NOT NULL) +
		(SELECT count(*) FROM prenotices WHERE created_by_sub IS NOT NULL)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("subs left %d %v", n, err)
	}
	doc = decodeBody[exportDoc[store.AccountExport]](t, e.vosCall("GET", "/vos/export?subject=sub-kasse"))
	if doc.Data.CreditorChanged || len(doc.Data.PrenoticesCreated) != 0 {
		t.Fatalf("export after erase %+v", doc.Data)
	}
}

// TestB2bLogs: the new routes, expiry and erasure leave no IBAN or part
// of it, no creditor ID, name, reference, pseudonym, amount or subject
// in the log.
func TestB2bLogs(t *testing.T) {
	e, kasse, family, own := formEnv(t)
	cred := makeCreditorID("DE", "ZZZ", "07777777777")
	mustStatus(t, e.do(kasse, "PUT", "/api/settings/creditor", creditorBody(cred)), http.StatusOK)
	wantError(t, e.do(kasse, "PUT", "/api/settings/creditor", creditorBody(cred[:10]+"9"+cred[11:])), http.StatusBadRequest, "invalid")
	newIBAN := makeIBAN("DE", "765432109876543219")
	mustStatus(t, e.do(kasse, "POST", "/api/mandates/"+family.ID+"/form", map[string]any{"lang": "de"}), http.StatusOK)
	mustStatus(t, e.do(kasse, "PATCH", "/api/mandates/"+family.ID, map[string]any{"iban": newIBAN, "holder_name": "Walburga Zahlerin"}), http.StatusOK)
	wantError(t, e.do(kasse, "PATCH", "/api/mandates/"+own.ID, map[string]any{"iban": newIBAN}), http.StatusConflict, "iban_exists")
	mustStatus(t, e.do(kasse, "POST", "/api/mandates/"+family.ID+"/holder-report", map[string]any{"lang": "en"}), http.StatusOK)
	mustStatus(t, e.do(kasse, "GET", "/api/mandates/"+family.ID+"/prenotices", nil), http.StatusOK)
	mustStatus(t, e.do(kasse, "POST", "/api/mandates/"+own.ID+"/revoke", map[string]any{"on": "2027-05-01"}), http.StatusOK)
	e.exec(`UPDATE mandates SET signed_on = '2020-01-01' WHERE id = ?`, family.ID)
	if n, err := e.store.ExpireMandates(t.Context()); err != nil || n != 1 {
		t.Fatalf("expired %d %v", n, err)
	}
	for _, s := range []string{anna, cleo} {
		mustStatus(t, e.vosCall("GET", "/vos/export?subject="+s+"&subject_kind=member"), http.StatusOK)
		mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+s+"&subject_kind=member"), http.StatusOK)
	}
	mustStatus(t, e.vosCall("GET", "/vos/export?subject=sub-kasse"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	logs := e.logs.String()
	if !strings.Contains(logs, `"route":"/api/mandates/{id}/form"`) || !strings.Contains(logs, `"route":"/api/settings/creditor"`) {
		t.Fatalf("expected lines missing:\n%s", logs)
	}
	ibanCred := "DE02120300000000202051"
	for _, secret := range []string{ibanDE, ibanAT, newIBAN, newIBAN[4:], newIBAN[:12], newIBAN[8:16], newIBAN[len(newIBAN)-4:], ibanCred, ibanCred[len(ibanCred)-8:],
		ibanDE[len(ibanDE)-8:], cred, cred[7:], creditorDE, "Walburga", "Hildegard", "Vorname", "Beispielstadt", family.Reference, own.Reference, "VFL-",
		family.ID, own.ID, anna, ben, cleo, "sub-kasse", "3100", "12000", "1550"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}
