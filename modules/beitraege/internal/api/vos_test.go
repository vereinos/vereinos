package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

// family sets up Anna paying by direct debit for her children Ben and
// Cleo, with a reduction for Anna and Ben, all saved by the account
// sub-kasse. It returns the session of sub-kasse.
func (e *env) family() *http.Cookie {
	e.t.Helper()
	kasse := e.signIn("sub-kasse", allRights...)
	red := create(e, kasse, "/api/reductions", map[string]any{"name": "Familienrabatt", "kind": "FIXED", "value": 98765, "needs_proof": true})
	for _, m := range []string{anna, ben} {
		create(e, kasse, "/api/member-reductions", map[string]any{"member": m, "reduction_id": red["id"], "valid_from": "2027-01-01", "proof_checked_on": "2026-12-01"})
	}
	create(e, kasse, "/api/fee-rates", feeRate(feeA, "2027-01-01", 54321))
	mustStatus(e.t, e.do(kasse, "PUT", "/api/payers/"+anna, map[string]any{"method": "DEBIT"}), http.StatusOK)
	for _, child := range []string{ben, cleo} {
		mustStatus(e.t, e.do(kasse, "PUT", "/api/payers/"+child, map[string]any{"method": "DEBIT", "payer_member": anna}), http.StatusOK)
	}
	return kasse
}

// TestConformance: Anna has charges and a payment, so her erasure keeps
// them and holds her; she holds the account of a mandate Dora pays
// through, which stays. The account sub-kasse has rows in the audit log,
// which stay.
func TestConformance(t *testing.T) {
	e := newEnv(t)
	kasse := e.family()
	e.mandateFamily(kasse)
	e.core.SetMemberships(membership(anna, "dep-1", feeA, "2020-01-01"))
	e.run(kasse, "2027")
	e.pay(kasse, e.current(kasse, anna, "2027").ID, 100)
	call := func(method, target string) *http.Response {
		return e.vosCall(method, target).Result()
	}
	raw := func(method, target, authorization string) *http.Response {
		r := httptest.NewRequest(method, target, nil)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		return e.serve(r).Result()
	}
	conformtest.Run(t, call, conformtest.Options{
		ModuleID: moduleID, Subject: "sub-kasse", UnknownSubject: "never-seen",
		MemberSubject: anna, UnknownMemberSubject: stranger,
		Retained: []string{"audit"},
		RetainedData: map[string][]string{"charges": {"charges"}, "payments": {"payments"}, "member_holds": {"held_since"},
			"audit": {"audit"}, "mandates": {"mandates"}},
		RequireRecordsV2: true, Raw: raw, Issuer: issuer, Kid: e.core.Key().Kid,
	})
}

type exportDoc[T any] struct {
	Contract    string `json:"contract"`
	Module      string `json:"module"`
	SubjectKind string `json:"subject_kind"`
	Data        T      `json:"data"`
}

func (e *env) memberExport(member string) (store.MemberExport, string) {
	e.t.Helper()
	w := e.vosCall("GET", "/vos/export?subject="+url.QueryEscape(member)+"&subject_kind=member")
	mustStatus(e.t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.Export, w.Body.Bytes()); err != nil {
		e.t.Fatal(err)
	}
	doc := decodeBody[exportDoc[store.MemberExport]](e.t, w)
	if doc.SubjectKind != "member" {
		e.t.Fatalf("subject_kind %q", doc.SubjectKind)
	}
	return doc.Data, w.Body.String()
}

// TestMemberExportErase: a parent with two children. The export of the
// parent says for how many she pays, never for whom; the children's say
// that another member pays, never who. Erasing the parent leaves the
// children without payer but with their own rows.
func TestMemberExportErase(t *testing.T) {
	e := newEnv(t)
	kasse := e.family()
	parent, body := e.memberExport(anna)
	if len(parent.Reductions) != 1 || parent.Reductions[0].Name != "Familienrabatt" || parent.Reductions[0].ProofCheckedOn == nil ||
		parent.Payer == nil || parent.Payer.Method != "DEBIT" || parent.Payer.PaidByOtherMember || parent.PaysForCount != 2 {
		t.Fatalf("parent %s", body)
	}
	for _, other := range []string{ben, cleo, "sub-kasse"} {
		if strings.Contains(body, other) {
			t.Errorf("export of the parent names %s", other)
		}
	}
	child, body := e.memberExport(cleo)
	if len(child.Reductions) != 0 || child.Payer == nil || !child.Payer.PaidByOtherMember || child.PaysForCount != 0 {
		t.Fatalf("child %s", body)
	}
	if strings.Contains(body, anna) {
		t.Error("export of the child names the parent")
	}

	w := e.vosCall("POST", "/vos/erase?subject="+anna+"&subject_kind=member")
	mustStatus(t, w, http.StatusOK)
	if got := strings.TrimSpace(w.Body.String()); got != `{"contract":"vos-erase.v1","module":"beitraege","subject_kind":"member","status":"erased","retained":[]}` {
		t.Fatalf("erase %s", got)
	}
	if after, body := e.memberExport(anna); len(after.Reductions) != 0 || after.Payer != nil || after.PaysForCount != 0 {
		t.Fatalf("after erase %s", body)
	}
	payers := decodeBody[[]store.Payer](t, e.do(kasse, "GET", "/api/payers", nil))
	if len(payers) != 2 || payers[0].Member != ben || payers[1].Member != cleo || payers[0].PayerMember != nil || payers[1].PayerMember != nil {
		t.Fatalf("children %+v", payers)
	}
	if reds := decodeBody[[]store.MemberReduction](t, e.do(kasse, "GET", "/api/member-reductions", nil)); len(reds) != 1 || reds[0].Member != ben {
		t.Fatalf("reductions %+v", reds)
	}
	// Sätze have no personal reference and stay.
	if rates := decodeBody[[]store.FeeRate](t, e.do(kasse, "GET", "/api/fee-rates", nil)); len(rates) != 1 {
		t.Fatalf("rates %+v", rates)
	}
}

// TestAccountExportErase: the account sees the payer rows it changed with
// updated_by_sub; erasing it clears the field and ends its sessions.
func TestAccountExportErase(t *testing.T) {
	e := newEnv(t)
	kasse := e.family()
	w := e.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	doc := decodeBody[exportDoc[store.AccountExport]](t, w)
	if doc.SubjectKind != "account" || len(doc.Data.PayersUpdated) != 3 || doc.Data.PayersUpdated[0].UpdatedBySub != "sub-kasse" ||
		!doc.Data.PayersUpdated[0].PaysSelf || doc.Data.PayersUpdated[1].PaysSelf {
		t.Fatalf("export %s", w.Body.String())
	}
	for _, m := range []string{anna, ben, cleo} {
		if strings.Contains(w.Body.String(), m) {
			t.Errorf("export of the account names member %s", m)
		}
	}
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	wantError(t, e.do(kasse, "GET", "/api/payers", nil), http.StatusUnauthorized, "unauthorized")
	reader := e.signIn("sub-reader", RightRead)
	for _, p := range decodeBody[[]store.Payer](t, e.do(reader, "GET", "/api/payers", nil)) {
		if p.UpdatedBySub != nil {
			t.Errorf("%s: updated_by_sub %s", p.Member, *p.UpdatedBySub)
		}
	}
}

func TestVosErrors(t *testing.T) {
	e := newEnv(t)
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
		{"GET", "/vos/export/files/x?subject=a", 404, "not_found"},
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
}

// TestLogs: writing, charge runs, cancellations, payments, export and
// erasure leave no pseudonym, subject, amount, period or name of a
// reduction in the log.
func TestLogs(t *testing.T) {
	e := newEnv(t)
	kasse := e.family()
	wantError(t, e.do(kasse, "PUT", "/api/payers/"+dora, map[string]any{"method": "DEBIT", "payer_member": ben}), http.StatusConflict, "payer_chain")
	e.core.SetMemberships(membership(anna, "dep-1", feeA, "2020-01-01"), membership(dora, "dep-1", feeA, "2020-01-01"))
	e.run(kasse, "2027")
	d := e.current(kasse, dora, "2027")
	mustStatus(t, e.do(kasse, "POST", "/api/payments", map[string]any{"charge_id": d.ID, "amount_cents": 4321, "paid_on": "2027-02-01", "method": "CASH", "note": "Quittung"}), http.StatusCreated)
	mustStatus(t, e.do(kasse, "POST", "/api/charges/"+d.ID+"/cancel", map[string]any{}), http.StatusCreated)
	wantError(t, e.do(kasse, "POST", "/api/charges/"+d.ID+"/cancel", map[string]any{}), http.StatusConflict, "already_cancelled")
	mustStatus(t, e.do(kasse, "POST", "/api/refunds", map[string]any{"charge_id": d.ID, "amount_cents": 4321, "paid_on": "2027-03-01"}), http.StatusCreated)
	for _, m := range []string{anna, ben} {
		mustStatus(t, e.vosCall("GET", "/vos/export?subject="+m+"&subject_kind=member"), http.StatusOK)
	}
	mustStatus(t, e.vosCall("GET", "/vos/export?subject=sub-kasse"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+anna+"&subject_kind=member"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+dora+"&subject_kind=member"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	// The core fails: the warning names the route, no member.
	down := newEnv(t)
	down.core.SetStatus(http.StatusInternalServerError)
	wantError(t, down.do(down.signIn("sub-kasse", allRights...), "PUT", "/api/payers/"+dora, map[string]any{"method": "DEBIT", "payer_member": ben}),
		http.StatusServiceUnavailable, "core_unavailable")
	logs := e.logs.String() + down.logs.String()
	if !strings.Contains(logs, `"msg":"core unavailable"`) {
		t.Fatalf("no warning for the core:\n%s", logs)
	}
	if !strings.Contains(logs, `"route":"/api/payers/{member}"`) || !strings.Contains(logs, `"msg":"erased"`) ||
		!strings.Contains(logs, `"msg":"charges created"`) || !strings.Contains(logs, `"route":"/api/charges/{id}/cancel"`) {
		t.Fatalf("expected lines missing:\n%s", logs)
	}
	for _, secret := range []string{anna, ben, cleo, dora, "sub-kasse", "98765", "54321", "4321", "Familienrabatt", "Kassenwartin", "Quittung",
		`"2027"`, d.ID, "period", "amount"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestRecordsDocumented: docs/datenschutz/beitraege.md names every record
// of /vos/records.
func TestRecordsDocumented(t *testing.T) {
	e := newEnv(t)
	w := e.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.RecordsV2, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Records []struct {
			ID string `json:"id"`
		} `json:"records"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "datenschutz", "beitraege.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range doc.Records {
		if !strings.Contains(string(text), "`"+r.ID+"`") {
			t.Errorf("docs/datenschutz/beitraege.md does not name `%s`", r.ID)
		}
	}
	// The retention of receipts is stated once, with the years of
	// store.RetainYears, and the questions for the maintainer.
	for _, want := range []string{"## Prüfpunkt R6", fmt.Sprintf("**%d Jahre**", store.RetainYears),
		"## Prüfpunkt R5/R7", fmt.Sprintf("**%d Monate**", store.MandateRetainMonths), fmt.Sprintf("**%d Jahre** (`audit`)", store.AuditRetainYears),
		"## Prüfpunkt R1/R2/R3", fmt.Sprintf("**%d Monate** ohne Einzug", store.MandateExpiryMonths), "`MandateExpiryMonths`", "`PrenoticePlanDraft`",
		"R4 (SMNDA", "## Prüfpunkt R4", "`MaxTransactions`", "`IsBankDay`", "`CollectionHorizonYears`"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("docs/datenschutz/beitraege.md lacks %q", want)
		}
	}
	if !strings.Contains(w.Body.String(), fmt.Sprintf("%d Jahre nach", store.RetainYears)) || !strings.Contains(w.Body.String(), fmt.Sprintf("%d years after", store.RetainYears)) {
		t.Error("/vos/records does not state the years of store.RetainYears")
	}
	for _, want := range []string{fmt.Sprintf("%d Monate nach", store.MandateRetainMonths), fmt.Sprintf("%d months after", store.MandateRetainMonths),
		fmt.Sprintf("verfällt %d Monate nach", store.MandateExpiryMonths), fmt.Sprintf("expires %d months after", store.MandateExpiryMonths),
		fmt.Sprintf("%d Jahre nach dem Eintrag", store.AuditRetainYears), fmt.Sprintf("%d years after the entry", store.AuditRetainYears)} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("/vos/records lacks %q", want)
		}
	}
	ledgerDocumented(t, w.Body.String())
}

// ledgerDocumented: every text on the cash book feed names the three ways
// to single persons (end-to-end ID, consecutive revisions, few debits)
// and that the entries are personal data; none claims that no single
// payment leaves the module (B9-i AK 12).
func ledgerDocumented(t *testing.T, records string) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..")
	texts := map[string]string{"/vos/records": records}
	de := []string{"aufeinanderfolgenden", "End-to-End-Kennung", "wenigen Lastschriften", "personenbezogene Daten"}
	en := []string{"consecutive", "end-to-end ID", "few debits", "personal data"}
	for name, want := range map[string][]string{
		"docs/datenschutz/beitraege.md":         de,
		"modules/beitraege/README.md":           de,
		"docs/hilfe/de/beitraege-abrechnung.md": de,
		"docs/hilfe/en/beitraege-abrechnung.md": en,
	} {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		texts[name] = string(b)
		for _, w := range want {
			if !strings.Contains(string(b), w) {
				t.Errorf("%s lacks %q", name, w)
			}
		}
	}
	for _, want := range []string{"aufeinanderfolgenden Revisionen", "consecutive revisions", "pseudonyme personenbezogene Daten", "pseudonymous personal data",
		"End-to-End-Kennung", "end-to-end ID", "wenigen Lastschriften", "few debits"} {
		if !strings.Contains(records, want) {
			t.Errorf("/vos/records lacks %q", want)
		}
	}
	for name, text := range texts {
		for _, wrong := range []string{"keine einzelne Zahlung", "einzelne Zahlungen gehen nicht", "no single payment", "anonym"} {
			if strings.Contains(text, wrong) {
				t.Errorf("%s says %q", name, wrong)
			}
		}
	}
}

// TestEraseForgetsMember: a pseudonym confirmed by the core a moment ago
// is erased; a write from a form still open must not bring it back from
// the cache.
func TestEraseForgetsMember(t *testing.T) {
	e := newEnv(t)
	kasse := e.family()
	e.core.SetMembers(2, ben, cleo, dora)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+anna+"&subject_kind=member"), http.StatusOK)
	red := create(e, kasse, "/api/reductions", map[string]any{"name": "x", "kind": "FIXED", "value": 1})
	for _, req := range []struct {
		method, target string
		body           any
	}{
		{"POST", "/api/member-reductions", map[string]any{"member": anna, "reduction_id": red["id"], "valid_from": "2028-01-01"}},
		{"PUT", "/api/payers/" + anna, map[string]any{"method": "DEBIT"}},
		{"PUT", "/api/payers/" + ben, map[string]any{"method": "DEBIT", "payer_member": anna}},
	} {
		wantError(t, e.do(kasse, req.method, req.target, req.body), http.StatusUnprocessableEntity, "unknown_member")
	}
	if after, body := e.memberExport(anna); len(after.Reductions) != 0 || after.Payer != nil || after.PaysForCount != 0 {
		t.Fatalf("after erase %s", body)
	}
}
