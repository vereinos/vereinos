package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/spenden/internal/daily"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// inKindDetails is the object in_kind of a gift that passes.
func inKindDetails() map[string]any {
	return map[string]any{"description": "Pflegebett Marke Sonnenschein", "age": "3 Jahre", "condition": "gut, gebraucht",
		"valuation_note": "Rechnung Möbelhaus Quellenstraße", "business_assets": false, "held_under_year": false, "purchase_price_cents": 200000,
		"valuation_basis": "INVOICE", "valuation_present": true, "not_service": true}
}

// inKindBody is a POST /api/donations of a gift in kind of the member
// donor donorID worth 4 321,00 €.
func inKindBody(donorID string) map[string]any {
	return map[string]any{"kind": "IN_KIND", "donor_id": donorID, "received_on": "2026-11-01", "amount_cents": 432100, "consideration": false,
		"member_obligation": false, "in_kind": inKindDetails()}
}

// giveInKind enters body and returns the donation.
func (e *env) giveInKind(cookie *http.Cookie, body map[string]any) store.Donation {
	e.t.Helper()
	w := e.do(cookie, "POST", "/api/donations", body)
	mustStatus(e.t, w, http.StatusCreated)
	return decodeBody[store.Donation](e.t, w)
}

// inKindIssue is a POST /api/receipts of a gift in kind.
func inKindIssue(donationID string) map[string]any {
	return merge(issueBody(donationID), map[string]any{"kind": "SINGLE_IN_KIND"})
}

// wantField checks status, code and field of an error.
func wantField(t *testing.T, w interface {
	Result() *http.Response
}, status int, code, field string) {
	t.Helper()
	res := w.Result()
	var e struct {
		Error string `json:"error"`
		Field string `json:"field"`
	}
	if res.StatusCode != status || json.NewDecoder(res.Body).Decode(&e) != nil || e.Error != code || e.Field != field {
		t.Fatalf("status %d %+v, want %d %s %s", res.StatusCode, e, status, code, field)
	}
}

// TestInKindDonationAPI: every rule of a gift in kind answers 400 with its
// field; the value may be the purchase price (AK 2).
func TestInKindDonationAPI(t *testing.T) {
	e := newEnv(t, "2026-11-26")
	kasse := e.readyClub()
	a := e.donor(kasse, map[string]any{"member": memberA}).ID
	for _, tc := range []struct {
		name   string
		change func(body, details map[string]any)
		code   string
		field  string
	}{
		{"no description", func(_, d map[string]any) { delete(d, "description") }, "invalid", "in_kind.description"},
		{"long description", func(_, d map[string]any) { d["description"] = strings.Repeat("x", 301) }, "invalid", "in_kind.description"},
		{"no age", func(_, d map[string]any) { delete(d, "age") }, "invalid", "in_kind.age"},
		{"long age", func(_, d map[string]any) { d["age"] = strings.Repeat("x", 51) }, "invalid", "in_kind.age"},
		{"no condition", func(_, d map[string]any) { d["condition"] = "" }, "invalid", "in_kind.condition"},
		{"long condition", func(_, d map[string]any) { d["condition"] = strings.Repeat("x", 101) }, "invalid", "in_kind.condition"},
		{"long note", func(_, d map[string]any) { d["valuation_note"] = strings.Repeat("x", 201) }, "invalid", "in_kind.valuation_note"},
		{"no origin", func(_, d map[string]any) { delete(d, "business_assets") }, "question_unanswered", "in_kind.business_assets"},
		{"no basis", func(_, d map[string]any) { delete(d, "valuation_basis") }, "invalid", "in_kind.valuation_basis"},
		{"service", func(_, d map[string]any) { d["not_service"] = false }, "invalid", "in_kind.not_service"},
		{"under a year without price", func(_, d map[string]any) {
			d["held_under_year"] = true
			delete(d, "purchase_price_cents")
		}, "invalid", "in_kind.purchase_price_cents"},
		{"above cost", func(b, d map[string]any) { d["held_under_year"], b["amount_cents"] = true, 200001 }, "value_above_cost", "amount_cents"},
		{"no details", func(b, _ map[string]any) { delete(b, "in_kind") }, "invalid", "in_kind"},
		{"details of money", func(b, _ map[string]any) { b["kind"] = "MONEY"; b["method"] = "TRANSFER" }, "invalid", "in_kind"},
		{"method", func(b, _ map[string]any) { b["method"] = "CASH" }, "invalid", "method"},
		{"unknown kind", func(b, _ map[string]any) { b["kind"] = "WAIVER" }, "invalid", "kind"},
		{"no consideration", func(b, _ map[string]any) { delete(b, "consideration") }, "question_unanswered", "consideration"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := inKindBody(a)
			tc.change(body, body["in_kind"].(map[string]any))
			wantField(t, e.do(kasse, "POST", "/api/donations", body), http.StatusBadRequest, tc.code, tc.field)
		})
	}
	if e.query(`SELECT count(*) FROM donations`) != int64(0) {
		t.Fatal("rows written")
	}
	body := inKindBody(a)
	body["amount_cents"], body["method"] = 200000, "OTHER"
	body["in_kind"].(map[string]any)["held_under_year"] = true
	d := e.giveInKind(kasse, body)
	if d.Kind != "IN_KIND" || d.Method != "OTHER" || d.AmountCents != 200000 || !d.Receiptable || d.InKind == nil || !d.InKind.HeldUnderYear {
		t.Fatalf("%+v %+v", d, d.InKind)
	}
	// Reading needs spenden.lesen and shows the details.
	w := e.do(e.signIn("sub-read", RightRead), "GET", "/api/donations?year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"description":"Pflegebett Marke Sonnenschein"`) || !strings.Contains(w.Body.String(), `"valuation_basis":"INVOICE"`) {
		t.Fatalf("list %s", w.Body.String())
	}
	if strings.Contains(e.dbText(), "Pflegebett") || strings.Contains(e.dbText(), "Quellenstraße") {
		t.Fatal("free text in plain text")
	}
}

// TestInKindNotReceiptableAPI: business assets and missing documents are
// stored with their notice; preview and issue are 409 (AK 3).
func TestInKindNotReceiptableAPI(t *testing.T) {
	e := newEnv(t, "2026-11-26")
	kasse := e.readyClub()
	a := e.donor(kasse, map[string]any{"member": memberA}).ID
	for field, notice := range map[string]string{"business_assets": "in_kind_business_assets", "valuation_present": "in_kind_valuation_missing"} {
		body := inKindBody(a)
		body["in_kind"].(map[string]any)[field] = field == "business_assets"
		d := e.giveInKind(kasse, body)
		if d.Receiptable || d.Notice == nil || *d.Notice != notice {
			t.Fatalf("%s: %+v", field, d)
		}
		wantError(t, e.do(kasse, "POST", "/api/receipts/preview", inKindIssue(d.ID)), http.StatusConflict, "not_receiptable")
		wantError(t, e.do(kasse, "POST", "/api/receipts", inKindIssue(d.ID)), http.StatusConflict, "not_receiptable")
	}
	if e.query(`SELECT count(*) FROM receipts`) != int64(0) {
		t.Fatal("receipt issued")
	}
}

// TestInKindReceiptAPI: the receipt after the form for gifts in kind
// shares the numbers of money, the chain stays complete, revocation and
// replacement work; a gift in kind is never in a collective receipt, a
// run or a simplified proof (AK 6 to AK 9).
func TestInKindReceiptAPI(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	kasse := e.readyClub()
	a := e.donor(kasse, map[string]any{"member": memberA}).ID
	money := e.give(kasse, a, true, "2026-03-01", 1000, "TRANSFER")
	g := e.giveInKind(kasse, inKindBody(a))
	e.issueManual(kasse, money, nil)
	wantError(t, e.do(kasse, "POST", "/api/receipts", issueBody(g.ID)), http.StatusBadRequest, "invalid")
	wantError(t, e.do(kasse, "POST", "/api/receipts", merge(issueBody(g.ID), map[string]any{"kind": "COLLECTIVE"})), http.StatusBadRequest, "invalid")
	w := e.do(kasse, "POST", "/api/receipts/preview", inKindIssue(g.ID))
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "Vorschau") || !strings.Contains(w.Body.String(), "Bestätigung über Sachzuwendungen") {
		t.Fatalf("preview %s", w.Body.String())
	}
	w = e.do(kasse, "POST", "/api/receipts", inKindIssue(g.ID))
	mustStatus(t, w, http.StatusCreated)
	first := w.Header().Get("X-Receipt-Id")
	page := w.Body.String()
	for _, want := range []string{"Bestätigung über Sachzuwendungen", "4.321,00 €", "viertausenddreihunderteinundzwanzig Euro", "01.11.2026",
		"Pflegebett Marke Sonnenschein", "Alter: 3 Jahre", "Zustand: gut, gebraucht", "Kaufpreis: 2.000,00 €", "aus dem Privatvermögen.",
		"Geeignete Unterlagen", "Finanzamtes Chemnitz-Süd", "nur zur Förderung des Sports verwendet wird", "Hinweis: Wer vorsätzlich",
		"Nr. 2026-0002"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	for _, absent := range []string{"Verzicht", "Mitgliedsbeitrag", "Quellenstraße"} {
		if strings.Contains(page, absent) {
			t.Errorf("page holds %q", absent)
		}
	}
	e.issueManual(kasse, e.give(kasse, a, true, "2026-04-01", 500, "TRANSFER"), nil)
	numbers := e.do(kasse, "GET", "/api/receipts/numbers?year=2026", nil)
	if !strings.Contains(numbers.Body.String(), `"state":"complete"`) || !strings.Contains(numbers.Body.String(), `"kind":"SINGLE_IN_KIND"`) ||
		!strings.Contains(numbers.Body.String(), `"number":"2026-0003"`) {
		t.Fatalf("numbers %s", numbers.Body.String())
	}
	mustStatus(t, e.do(kasse, "POST", "/api/receipts/"+first+"/revoke", map[string]any{"reason": "Wert falsch", "confirm": true}), http.StatusOK)
	w = e.do(kasse, "POST", "/api/receipts", merge(inKindIssue(g.ID), map[string]any{"replaces_id": first}))
	mustStatus(t, w, http.StatusCreated)
	if w.Header().Get("X-Receipt-Number") != "2026-0004" ||
		!strings.Contains(w.Body.String(), "Diese Bestätigung ersetzt die Bestätigung Nr. 2026-0002 vom 10.12.2026, die hiermit ungültig ist.") {
		t.Fatalf("replacement %s", w.Body.String())
	}
	if !strings.Contains(e.do(kasse, "GET", "/api/receipts/numbers?year=2026", nil).Body.String(), `"state":"complete"`) {
		t.Fatal("chain broken")
	}
	// Money only: the collective receipt of the year finds nothing open,
	// the run counts no gift in kind, the simplified proof refuses.
	other := e.giveInKind(kasse, inKindBody(a))
	wantError(t, e.do(kasse, "POST", "/api/receipts/collective/preview", map[string]any{"donor_id": a, "year": 2026, "recipient": manualAddress}),
		http.StatusConflict, "nothing_to_receipt")
	run := e.do(kasse, "POST", "/api/receipts/runs/preview", map[string]any{"year": 2026})
	mustStatus(t, run, http.StatusOK)
	if !strings.Contains(run.Body.String(), `"donors":0`) || !strings.Contains(run.Body.String(), `"donations":0`) {
		t.Fatalf("run %s", run.Body.String())
	}
	wantError(t, e.do(kasse, "POST", "/api/simple-proofs/preview", map[string]any{"donation_id": other.ID}), http.StatusConflict, "not_money")
	wantError(t, e.do(kasse, "POST", "/api/simple-proofs", map[string]any{"donation_id": other.ID, "confirm": true}), http.StatusConflict, "not_money")
	// The cancellation of a gift in kind is its counter entry; afterwards
	// it gets no receipt.
	cancel := e.do(kasse, "POST", "/api/donations/"+other.ID+"/cancel", map[string]any{"reason": "RETURNED"})
	mustStatus(t, cancel, http.StatusCreated)
	if c := decodeBody[store.Donation](t, cancel); c.AmountCents != -432100 || c.Kind != "IN_KIND" || c.InKind != nil {
		t.Fatalf("cancel %+v", c)
	}
	wantError(t, e.do(kasse, "POST", "/api/receipts", inKindIssue(other.ID)), http.StatusConflict, "not_receiptable")
}

// TestInKindLocksAndRights: an expired notice locks receipts in kind;
// entering needs spenden.verwalten, issuing spenden.bestaetigen (AK 10);
// without the data key entering is 503 (key_unavailable).
func TestInKindLocksAndRights(t *testing.T) {
	e := newEnv(t, "2026-11-26")
	kasse := e.readyClub()
	a := e.donor(kasse, map[string]any{"member": memberA}).ID
	for _, tc := range []struct {
		rights []string
		want   int
	}{
		{[]string{RightRead}, http.StatusForbidden},
		{[]string{RightRead, RightConfirm}, http.StatusForbidden},
		{[]string{RightRead, RightManage}, http.StatusCreated},
	} {
		mustStatus(t, e.do(e.signIn("sub-x", tc.rights...), "POST", "/api/donations", inKindBody(a)), tc.want)
	}
	mustStatus(t, e.do(nil, "POST", "/api/donations", inKindBody(a)), http.StatusUnauthorized)
	g := e.giveInKind(kasse, inKindBody(a))
	for _, tc := range []struct {
		rights []string
		want   int
	}{
		{[]string{RightRead}, http.StatusForbidden},
		{[]string{RightRead, RightManage}, http.StatusForbidden},
		{[]string{RightRead, RightConfirm}, http.StatusOK},
	} {
		mustStatus(t, e.do(e.signIn("sub-y", tc.rights...), "POST", "/api/receipts/preview", inKindIssue(g.ID)), tc.want)
	}
	e.setToday("2030-03-16")
	wantError(t, e.do(kasse, "POST", "/api/receipts/preview", inKindIssue(g.ID)), http.StatusConflict, "exemption_expired")
	wantError(t, e.do(kasse, "POST", "/api/receipts", inKindIssue(g.ID)), http.StatusConflict, "exemption_expired")

	noKey := newEnvAt(t, filepath.Join(t.TempDir(), "spenden.db"), "2026-11-26", store.Options{})
	noKey.core.SetMembers(1000, memberA)
	k := noKey.signIn("sub-kasse", allRights...)
	b := noKey.donor(k, map[string]any{"member": memberA}).ID
	wantError(t, noKey.do(k, "POST", "/api/donations", inKindBody(b)), http.StatusServiceUnavailable, "key_unavailable")
}

// TestInKindVosAndLogs: the export of a member names the details, records
// name in_kind_details, erasure keeps them, the daily run deletes them
// after their period (AK 11); the log holds no free text and no amount
// (AK 12).
func TestInKindVosAndLogs(t *testing.T) {
	e := newEnv(t, "2016-03-01")
	e.core.SetMembers(1000, memberA)
	kasse := e.signIn("sub-kasse", allRights...)
	a := e.donor(kasse, map[string]any{"member": memberA}).ID
	body := inKindBody(a)
	body["received_on"] = "2016-02-01"
	g := e.giveInKind(kasse, body)
	wantField(t, e.do(kasse, "POST", "/api/donations", merge(inKindBody(a), map[string]any{"amount_cents": 7654321})),
		http.StatusBadRequest, "invalid", "received_on")
	exp := decodeBody[exportDoc[store.MemberExport]](t, e.vosCall("GET", "/vos/export?subject="+memberA+"&subject_kind=member"))
	if len(exp.Data.Donations) != 1 || exp.Data.Donations[0].InKind == nil || *exp.Data.Donations[0].InKind.Condition != "gut, gebraucht" || exp.Data.Donations[0].InKind.DetailsUnavailable {
		t.Fatalf("export %+v", exp.Data.Donations)
	}
	records := e.vosCall("GET", "/vos/records").Body.String()
	if !strings.Contains(records, `"id":"in_kind_details"`) || !strings.Contains(records, "§ 50 Abs. 7 EStDV") {
		t.Fatalf("records %s", records)
	}
	w := e.vosCall("POST", "/vos/erase?subject="+memberA+"&subject_kind=member")
	if !strings.Contains(w.Body.String(), `"retained":["donations","donors","in_kind_details"]`) {
		t.Fatalf("erase %s", w.Body.String())
	}
	e.setToday("2024-12-31")
	daily.Run(context.Background(), e.store, nil, e.log)
	if e.query(`SELECT count(*) FROM in_kind_details`) != int64(1) {
		t.Fatal("deleted early")
	}
	e.setToday("2025-01-01")
	daily.Run(context.Background(), e.store, nil, e.log)
	if e.query(`SELECT count(*) FROM in_kind_details`) != int64(0) || e.query(`SELECT count(*) FROM donations`) != int64(0) {
		t.Fatal("not purged")
	}
	logs := e.logs.String()
	if !strings.Contains(logs, `/api/donations`) {
		t.Fatalf("log lacks requests:\n%s", logs)
	}
	for _, secret := range []string{"Pflegebett", "Sonnenschein", "3 Jahre", "gebraucht", "Quellenstraße", "Möbelhaus", "432100", "7654321", memberA, g.ID, a, "sub-kasse"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}
