package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/spenden/internal/daily"
	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/modules/spenden/internal/notify"
	"github.com/vereinos/vereinos/modules/spenden/internal/retention"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

// setUp saves the club data and one notice as sub-kasse.
func (e *env) setUp() (*http.Cookie, store.Exemption) {
	e.t.Helper()
	kasse := e.signIn("sub-kasse", allRights...)
	mustStatus(e.t, e.do(kasse, "PUT", "/api/settings", validSettings()), http.StatusOK)
	w := e.do(kasse, "POST", "/api/exemptions", validExemption())
	mustStatus(e.t, w, http.StatusCreated)
	return kasse, decodeBody[store.Exemption](e.t, w)
}

// TestConformance: the account sub-kasse has entered a notice and saved
// the settings; its rows of the audit log stay after the erasure.
func TestConformance(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse, _ := e.setUp()
	e.core.SetMembers(1000, memberA)
	mem := e.donor(kasse, map[string]any{"member": memberA})
	w := e.do(kasse, "POST", "/api/donations", donation(mem.ID, true))
	mustStatus(t, w, http.StatusCreated)
	e.donor(kasse, external("Erika", "Weg 1", "09111", "Chemnitz"))
	mustStatus(t, e.do(kasse, "PUT", "/api/settings", receiptSettings()), http.StatusOK)
	mustStatus(t, e.do(kasse, "POST", "/api/settings/backup-confirmed", map[string]any{"confirm": true}), http.StatusOK)
	mustStatus(t, e.do(kasse, "POST", "/api/exemptions", receiptExemption()), http.StatusCreated)
	mustStatus(t, e.do(kasse, "POST", "/api/receipts", issueBody(decodeBody[store.Donation](t, w).ID)), http.StatusCreated)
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
		MemberSubject: memberA, UnknownMemberSubject: memberB,
		Retained:         []string{"audit"},
		RetainedData:     map[string][]string{"audit": {"audit"}, "donations": {"donations"}, "donors": {"donor"}, "receipts": {"receipts"}},
		RequireRecordsV2: true, Raw: raw, Issuer: issuer, Kid: e.core.Key().Kid,
	})
}

type exportDoc[T any] struct {
	Contract    string `json:"contract"`
	Module      string `json:"module"`
	SubjectKind string `json:"subject_kind"`
	Data        T      `json:"data"`
}

// TestAccountExportErase: export names the notices (ID, kind, day), the
// settings and the audit rows of the account; erase clears created_by_sub
// and updated_by_sub, keeps audit.sub and ends the sessions (AK 12).
func TestAccountExportErase(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse, ex := e.setUp()
	donor := e.donor(kasse, external("Erika Extern", "Weg 1", "09111", "Chemnitz"))
	gift := decodeBody[store.Donation](t, e.do(kasse, "POST", "/api/donations", donation(donor.ID, false)))
	w := e.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.Export, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	doc := decodeBody[exportDoc[store.AccountExport]](t, w)
	if doc.SubjectKind != "account" || len(doc.Data.ExemptionsCreated) != 1 || doc.Data.ExemptionsCreated[0] != (store.ExemptionRef{ID: ex.ID, Kind: "FREISTELLUNG", IssuedOn: "2021-03-15"}) ||
		doc.Data.SettingsUpdatedAt == nil || len(doc.Data.Audit) != 4 ||
		len(doc.Data.DonorsCreated) != 1 || doc.Data.DonorsCreated[0] != (store.EntryRef{ID: donor.ID, CreatedOn: "2026-11-24"}) ||
		len(doc.Data.DonationsCreated) != 1 || doc.Data.DonationsCreated[0] != (store.EntryRef{ID: gift.ID, CreatedOn: "2026-11-24"}) {
		t.Fatalf("export %s", w.Body.String())
	}
	for _, s := range []string{"Förderung", "Finanzamt", "Erika", "214/123", "5000", "09111"} {
		if strings.Contains(w.Body.String(), s) {
			t.Errorf("export holds %q", s)
		}
	}
	w = e.vosCall("POST", "/vos/erase?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"retained":["audit"]`) {
		t.Fatalf("erase %s", w.Body.String())
	}
	wantError(t, e.do(kasse, "GET", "/api/settings", nil), http.StatusUnauthorized, "unauthorized")
	if n := e.query(`SELECT count(*) FROM exemptions WHERE created_by_sub IS NOT NULL`); n != int64(0) {
		t.Fatal("created_by_sub left")
	}
	if n := e.query(`SELECT count(*) FROM settings WHERE updated_by_sub IS NOT NULL`); n != int64(0) {
		t.Fatal("updated_by_sub left")
	}
	for _, table := range []string{"donors", "donations"} {
		if n := e.query(`SELECT count(*) FROM ` + table + ` WHERE created_by_sub IS NOT NULL`); n != int64(0) {
			t.Fatalf("%s.created_by_sub left", table)
		}
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE sub = 'sub-kasse'`); n != int64(4) {
		t.Fatalf("audit rows %v", n)
	}
	after := decodeBody[exportDoc[store.AccountExport]](t, e.vosCall("GET", "/vos/export?subject=sub-kasse"))
	if len(after.Data.ExemptionsCreated) != 0 || len(after.Data.DonorsCreated) != 0 || len(after.Data.DonationsCreated) != 0 ||
		after.Data.SettingsUpdatedAt != nil || len(after.Data.Audit) != 4 {
		t.Fatalf("after erase %+v", after.Data)
	}
	// An account without audit rows retains nothing.
	w = e.vosCall("POST", "/vos/erase?subject=never-seen")
	if !strings.Contains(w.Body.String(), `"retained":[]`) {
		t.Fatalf("erase %s", w.Body.String())
	}
}

// TestMember: a member the module does not know has an empty export of
// the same form and nothing to erase.
func TestMember(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.setUp()
	w := e.vosCall("GET", "/vos/export?subject=sub-kasse&subject_kind=member")
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.Export, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.Body.String(), `"subject_kind":"member","data":{"donor":null,"donations":[],"receipts":[],"simple_proofs":[]}`) {
		t.Fatalf("export %s", w.Body.String())
	}
	w = e.vosCall("POST", "/vos/erase?subject=sub-kasse&subject_kind=member")
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.Erase, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.Body.String(), `"retained":[]`) || e.query(`SELECT count(*) FROM exemptions WHERE created_by_sub = 'sub-kasse'`) != int64(1) {
		t.Fatalf("erase %s", w.Body.String())
	}
}

func TestVosErrors(t *testing.T) {
	e := newEnv(t, "2026-11-24")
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
		{"GET", "/vos/unknown", 404, "not_found"},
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

// TestLogs: writing, the daily run, export and erasure leave no subject,
// role name, tax number, signer or club name in the log (AK 12).
func TestLogs(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.setUp()
	setup := e.signIn("sub-kasse", allRights...)
	body := validSettings()
	body["notify_role"] = "jugendwart"
	wantError(t, e.do(setup, "PUT", "/api/settings", body), http.StatusUnprocessableEntity, "unknown_role")
	wantError(t, e.do(setup, "POST", "/api/exemptions", map[string]any{"kind": "FREISTELLUNG", "office": "Finanzamt Chemnitz-Süd"}), http.StatusBadRequest, "invalid")
	// The notice from 2021 expires in 2026: the run notifies the role.
	e.setToday("2026-03-16")
	send := notify.New(notify.Config{CoreURL: e.core.URL(), ClientID: moduleID, ClientSecret: secret, Client: http.DefaultClient})
	daily.Run(context.Background(), e.store, send, e.log)
	if len(e.core.Notifications()) != 1 {
		t.Fatal("no notification")
	}
	mustStatus(t, e.vosCall("GET", "/vos/export?subject=sub-kasse"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	e.core.SetRolesStatus(http.StatusInternalServerError)
	body["notify_role"] = "kassenwart"
	wantError(t, e.do(e.signIn("sub-two", allRights...), "PUT", "/api/settings", body), http.StatusServiceUnavailable, "core_unavailable")
	logs := e.logs.String()
	for _, want := range []string{`"msg":"erased"`, `"msg":"core unavailable"`, "exemption notification sent", `"route":"/api/settings"`} {
		if !strings.Contains(logs, want) {
			t.Errorf("log lacks %s:\n%s", want, logs)
		}
	}
	for _, secret := range []string{"sub-kasse", "sub-two", "kassenwart", "jugendwart", "vorstand", "214/123/45678", "Erika", "Mustermann",
		"Grün-Weiß", "Chemnitz", "Sportweg", "Förderung", "spenden-exemption-"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestRecordsDocumented: docs/datenschutz/spenden.md names every record of
// /vos/records, and both state the periods of package retention.
func TestRecordsDocumented(t *testing.T) {
	e := newEnv(t, "2026-11-24")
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
	text, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "datenschutz", "spenden.md"))
	if err != nil {
		t.Fatal(err)
	}
	storages := map[string]bool{}
	for _, r := range doc.Records {
		storages[r.Storage] = true
		if !strings.Contains(string(text), "`"+r.ID+"`") {
			t.Errorf("docs/datenschutz/spenden.md does not name `%s`", r.ID)
		}
	}
	for _, table := range []string{"settings", "exemptions", "audit", "donors", "donations", "in_kind_details", "imports", "receipts", "simple_proofs", "ledger_feed", "memory"} {
		if !storages[table] {
			t.Errorf("/vos/records names no record in %s", table)
		}
	}
	body := w.Body.String()
	for _, want := range []string{
		fmt.Sprintf("%d Jahre nach dem Eintrag", retention.AuditYears), fmt.Sprintf("%d years after the entry", retention.AuditYears),
		fmt.Sprintf("%d Jahre nach der Ausstellung", retention.ReceiptYears), fmt.Sprintf("%d years after issue", retention.ReceiptYears),
		fmt.Sprintf("%d Jahre nach dem Eingang", retention.DonationYears), fmt.Sprintf("%d years after receipt", retention.DonationYears),
		fmt.Sprintf("%d Jahr ab Erfassung", retention.DonorYears), "Finanzamt auf Anforderung", `"authority"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/vos/records lacks %q", want)
		}
	}
	for _, want := range []string{"## Prüfpunkte R3/R13", fmt.Sprintf("**%d Jahre** (`audit`)", retention.AuditYears),
		fmt.Sprintf("**%d Jahre**", retention.ReceiptYears), fmt.Sprintf("**%d Jahre**", retention.DonationYears),
		fmt.Sprintf("**%d Jahre** ab dem Datum", exemption.NoticeYears), fmt.Sprintf("**%d Monate**", exemption.WarnMonths),
		"`internal/retention`", "`internal/exemption`"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("docs/datenschutz/spenden.md lacks %q", want)
		}
	}
	ledgerDocumented(t, body)
}

// TestRecordsNoReaders: who saved, entered, imported or issued
// something and the audit log are shown by no route of the module, so
// neither /vos/records nor its row in docs/datenschutz/spenden.md names
// readers with spenden.lesen for them (S7-ii).
func TestRecordsNoReaders(t *testing.T) {
	const docCell = "im Verein niemand über das Modul; Auskunft über `/vos/export`"
	text, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "datenschutz", "spenden.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for line := range strings.SplitSeq(string(text), "\n") {
		if id, rest, ok := strings.Cut(strings.TrimPrefix(line, "| `"), "` |"); ok && strings.HasPrefix(line, "| `") {
			cells := strings.Split(strings.TrimSuffix(rest, " |"), " | ")
			rows[id] = cells[len(cells)-1]
		}
	}
	byID := map[string]record{}
	for _, r := range processing {
		byID[r.ID] = r
	}
	for _, id := range []string{"settings_updated_by", "exemptions_created_by", "audit", "donors_created_by", "donations_created_by", "imports", "receipts_issued_by"} {
		r, ok := byID[id]
		if !ok {
			t.Errorf("/vos/records lacks %s", id)
			continue
		}
		if r.Recipients != noReaders || len(r.RecipientCategories) != 0 {
			t.Errorf("/vos/records %s: %+v %v", id, r.Recipients, r.RecipientCategories)
		}
		if got := rows[id]; got != docCell {
			t.Errorf("docs/datenschutz/spenden.md %s: recipients %q, want %q", id, got, docCell)
		}
	}
	// Those that a route shows keep their readers.
	for _, id := range []string{"signer_name", "donors"} {
		if !strings.Contains(byID[id].Recipients.De, "spenden.lesen") || !strings.Contains(rows[id], "spenden.lesen") {
			t.Errorf("%s lost its readers", id)
		}
	}
}

// ledgerDocumented: every text on the cash book feed says that
// consecutive revisions show single amounts, and none claims that no
// single donation leaves the module (security review S7-i, round 1).
func ledgerDocumented(t *testing.T, records string) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..")
	texts := map[string]string{"/vos/records": records}
	for name, want := range map[string]string{
		"docs/datenschutz/spenden.md": "aufeinanderfolgenden Revisionen",
		"modules/spenden/README.md":   "aufeinanderfolgenden Revisionen",
		"docs/hilfe/de/spenden.md":    "aufeinanderfolgenden Ständen",
		"docs/hilfe/en/spenden.md":    "consecutive states",
	} {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		texts[name] = string(b)
		if !strings.Contains(string(b), want) {
			t.Errorf("%s lacks %q", name, want)
		}
	}
	for _, want := range []string{"aufeinanderfolgenden Revisionen", "consecutive revisions", "pseudonyme personenbezogene Daten", "pseudonymous personal data"} {
		if !strings.Contains(records, want) {
			t.Errorf("/vos/records lacks %q", want)
		}
	}
	for name, text := range texts {
		for _, wrong := range []string{"keine einzelne Zuwendung", "einzelne Zuwendungen", "einzelne Spenden gehen nicht", "Namen, einzelne Spenden",
			"no single donation", "single donations", "keinen Personenbezug speichert"} {
			if strings.Contains(text, wrong) {
				t.Errorf("%s still says %q", name, wrong)
			}
		}
	}
}
