package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

// ledgerData books the collection of bookedEnv (2027), returns Cleo's
// item with a bank fee, pays the fee in cash, enters two transfers on one
// day (a revision), one in 2026, an offset and a refund. It returns every
// value that must not leave the module, and the SEPA identifiers that may
// only in bank_ref.
func ledgerData(t *testing.T, mark string) (e *env, secrets, sepa []string) {
	t.Helper()
	e, kasse, now := collectionEnvClock(t, mark)
	c := e.newCollection(kasse)
	target := "/api/collections/" + c.ID + "/state"
	mustStatus(t, e.do(kasse, "POST", target, map[string]any{"to": "SUBMITTED"}), http.StatusOK)
	*now = time.Date(2027, 3, 3, 7, 0, 0, 0, time.UTC)
	mustStatus(t, e.do(kasse, "POST", target, map[string]any{"to": "BOOKED"}), http.StatusOK)
	*now = time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)
	w := e.do(kasse, "POST", returnTarget(c.Items[1].ID), map[string]any{"returned_on": "2027-03-08", "reason": "AM04", "fee_cents": 350,
		"fee_actual": true})
	mustStatus(t, w, http.StatusCreated)
	fee := *decodeBody[store.ReturnResult](t, w).FeeChargeID
	pay := func(charge string, cents int64, on, method string) {
		t.Helper()
		w := e.do(kasse, "POST", "/api/payments", map[string]any{"charge_id": charge, "amount_cents": cents, "paid_on": on, "method": method,
			"note": "Notiz Geheim"})
		mustStatus(t, w, http.StatusCreated)
		secrets = append(secrets, decodeBody[store.Payment](t, w).ID)
	}
	pay(fee, 350, "2027-03-09", "CASH")
	var cleoCharge string
	for _, ch := range e.charges(kasse, "?member="+cleo+"&period=2027") {
		if ch.FeeTypeID == feeA && ch.CancelsChargeID == nil {
			cleoCharge = ch.ID
		}
	}
	pay(cleoCharge, 6000, "2027-03-09", "TRANSFER")
	pay(cleoCharge, 7000, "2027-03-09", "TRANSFER")
	pay(cleoCharge, 500, "2026-12-30", "OTHER")
	mustStatus(t, e.do(kasse, "POST", "/api/refunds", map[string]any{"charge_id": cleoCharge, "amount_cents": 1500, "paid_on": "2027-03-10"}),
		http.StatusCreated)
	rows, err := e.store.Charges(context.Background(), store.ChargeFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range rows {
		secrets = append(secrets, ch.ID, ch.Member, ch.FeeTypeID, `"`+ch.DepartmentID+`"`)
	}
	secrets = append(secrets, c.ID, anna, ben, cleo, dora, "sub-kasse", "AM04", "Notiz Geheim", "Hildegard", "Kontoinhaberin", "rf:")
	for _, it := range c.Items {
		secrets = append(secrets, it.ID, it.MandateReference, `"`+it.IBAN[len(it.IBAN)-4:]+`"`)
	}
	ms, err := e.store.Mandates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		secrets = append(secrets, m.ID, m.Reference)
	}
	e.exec(`SELECT 1`)
	q, err := e.db.Query(`SELECT msg_id FROM collections UNION ALL SELECT end_to_end_id FROM collection_items`)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	for q.Next() {
		var v string
		if err := q.Scan(&v); err != nil {
			t.Fatal(err)
		}
		sepa = append(sepa, v)
	}
	return e, secrets, sepa
}

func ledgerKinds() []string {
	var out []string
	for _, k := range store.LedgerKinds() {
		out = append(out, k.Kind)
	}
	return out
}

type ledgerAnswer struct {
	Epoch   string           `json:"epoch"`
	Head    int64            `json:"head"`
	Entries []map[string]any `json:"entries"`
}

func readLedger(t *testing.T, e *env) (ledgerAnswer, string) {
	t.Helper()
	w := e.vosCall("GET", conformtest.LedgerTarget(0, vosconform.MaxLedgerPage))
	mustStatus(t, w, http.StatusOK)
	var a ledgerAnswer
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	return a, w.Body.String()
}

// TestLedgerConformance: GET /vos/ledger and /vos/ledger/ids pass the
// checks of the SDK for both years of the test data, which have every
// kind and a revision (B9-i AK 3).
func TestLedgerConformance(t *testing.T) {
	e, _, _ := ledgerData(t, "")
	raw := func(method, target, authorization string) *http.Response {
		r := httptest.NewRequest(method, target, nil)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		return e.serve(r).Result()
	}
	call := func(method, target string) *http.Response { return e.vosCall(method, target).Result() }
	for _, year := range []int{2026, 2027} {
		conformtest.Ledger(t, call, conformtest.LedgerOptions{ModuleID: moduleID, Kinds: ledgerKinds(), Year: year,
			Raw: raw, Issuer: issuer, Kid: e.core.Key().Kid})
	}
	page, body := readLedger(t, e)
	kinds := map[string]bool{}
	revision, years := false, map[string]bool{}
	for _, x := range page.Entries {
		kinds[x["kind"].(string)] = true
		revision = revision || x["rev"].(float64) > 1
		years[x["date"].(string)[:4]] = true
	}
	if len(kinds) != len(ledgerKinds()) || !revision || !years["2026"] || !years["2027"] {
		t.Fatalf("test data lack a kind, a revision or a year: %s", body)
	}
	if page.Head != int64(len(page.Entries)) {
		t.Fatalf("head %d, %d entries", page.Head, len(page.Entries))
	}
}

// TestLedgerNoIdentifiers: no answer of the feed holds a pseudonym, an ID
// of a charge, payment, collection, item or mandate, a reference, a
// holder, IBAN digits, a fee type, a department, a reason code or a note;
// MsgId and end-to-end IDs only in bank_ref (B9-i AK 8).
func TestLedgerNoIdentifiers(t *testing.T) {
	e, secrets, sepa := ledgerData(t, "")
	secrets = append(secrets, `"src"`, `"retain_until"`, "RETURN", "DEBIT", "OFFSET")
	for _, target := range []string{conformtest.LedgerTarget(0, vosconform.MaxLedgerPage),
		conformtest.LedgerIDsTarget(2027, 0, vosconform.MaxLedgerIDsPage), conformtest.LedgerIDsTarget(2026, 0, vosconform.MaxLedgerIDsPage)} {
		w := e.vosCall("GET", target)
		mustStatus(t, w, http.StatusOK)
		body := w.Body.String()
		for _, s := range secrets {
			if strings.Contains(body, s) {
				t.Errorf("%s holds %q", target, s)
			}
		}
		var page struct {
			Entries []map[string]any `json:"entries"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		for _, entry := range page.Entries {
			for field, v := range entry {
				if field == "bank_ref" {
					continue
				}
				raw, _ := json.Marshal(v)
				for _, s := range sepa {
					if strings.Contains(string(raw), s) {
						t.Errorf("%s: %s holds a SEPA identifier", target, field)
					}
				}
			}
		}
	}
	page, body := readLedger(t, e)
	refs := 0
	for _, x := range page.Entries {
		if ref, ok := x["bank_ref"].(map[string]any); ok {
			refs++
			for k := range ref {
				if k != "msg_id" && k != "pmt_inf_id" && k != "end_to_end_id" {
					t.Errorf("bank_ref.%s", k)
				}
			}
		}
	}
	if refs != 3 {
		t.Fatalf("%d entries with bank_ref: %s", refs, body)
	}
	if logs := e.logs.String(); strings.Contains(logs, "Beitragseinzug vom") || strings.Contains(logs, "Mitgliedsbeiträge") {
		t.Fatal("the log holds a text of the feed")
	}
}

// TestLedgerParams: wrong parameters 400 invalid before anything else, the
// limits those of the SDK, other methods 405 with Allow: GET.
func TestLedgerParams(t *testing.T) {
	if maxLedgerPage != vosconform.MaxLedgerPage || maxLedgerIDsPage != vosconform.MaxLedgerIDsPage || maxLedgerSeq != vosconform.MaxLedgerSeq {
		t.Fatal("limits differ from vosconform")
	}
	e := newEnv(t)
	for _, target := range []string{
		"/vos/ledger", "/vos/ledger?after=0", "/vos/ledger?limit=1", "/vos/ledger?after=+1&limit=1", "/vos/ledger?after=0&after=1&limit=1",
		"/vos/ledger?after=0&limit=1x", "/vos/ledger?after=9007199254740992&limit=1", "/vos/ledger?after=0&limit=", "/vos/ledger?after=0&limit=201",
		"/vos/ledger/ids?year=2101&after=0&limit=1", "/vos/ledger/ids?year=26&after=0&limit=1", "/vos/ledger/ids?year=2026&after=0&limit=2001",
		"/vos/ledger/ids?year=2026&limit=1",
	} {
		wantError(t, e.vosCall("GET", target), http.StatusBadRequest, "invalid")
	}
	w := e.vosCall("GET", "/vos/ledger?after=9007199254740991&limit=200")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"head":0,"entries":[]`) {
		t.Fatalf("empty feed %s", w.Body.String())
	}
	for _, target := range []string{"/vos/ledger?after=0&limit=1", "/vos/ledger/ids?year=2026&after=0&limit=1"} {
		w := e.vosCall("POST", target)
		wantError(t, w, http.StatusMethodNotAllowed, "method_not_allowed")
		if w.Header().Get("Allow") != "GET" {
			t.Fatalf("Allow %q", w.Header().Get("Allow"))
		}
	}
}

// TestLedgerRestore: while a restore waits for its confirmation both
// endpoints answer 503 unavailable; afterwards with a new epoch and the
// same entries (B9-i AK 10).
func TestLedgerRestore(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "restored_at")
	if err := os.WriteFile(mark, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e, _, _ := ledgerData(t, mark)
	before, beforeBody := readLedger(t, e)
	if err := os.WriteFile(mark, []byte("2027-03-09T02:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{conformtest.LedgerTarget(0, 200), conformtest.LedgerIDsTarget(2027, 0, 2000)} {
		wantError(t, e.vosCall("GET", target), http.StatusServiceUnavailable, "unavailable")
	}
	kasse := e.signIn("sub-kasse", allRights...)
	mustStatus(t, e.do(kasse, "POST", "/api/collections/restore-ack", map[string]any{"restored_at": "2027-03-09T02:00:00Z"}), http.StatusOK)
	after, afterBody := readLedger(t, e)
	if after.Epoch == before.Epoch || after.Head != before.Head ||
		strings.Replace(afterBody, after.Epoch, before.Epoch, 1) != beforeBody {
		t.Fatalf("before %s\nafter %s", beforeBody, afterBody)
	}
	mustStatus(t, e.vosCall("GET", conformtest.LedgerIDsTarget(2027, 0, 2000)), http.StatusOK)
}

// TestLedgerEraseKeepsFeed: /vos/erase of a member and of the account and
// purging charges and collections leave the feed as it is (B9-i AK 11).
func TestLedgerEraseKeepsFeed(t *testing.T) {
	e, _, _ := ledgerData(t, "")
	_, before := readLedger(t, e)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+cleo+"&subject_kind=member"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	ctx := context.Background()
	if _, err := e.store.PurgeCharges(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.PurgeCollections(ctx); err != nil {
		t.Fatal(err)
	}
	if _, after := readLedger(t, e); after != before {
		t.Fatalf("feed changed:\n%s\n%s", before, after)
	}
}

// TestManifestLedger: module.json lists exactly the kinds of the store,
// with their names, all personal (B9-i AK 1).
func TestManifestLedger(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Provides struct {
			Ledger struct {
				Kinds []struct {
					Kind     string            `json:"kind"`
					Name     map[string]string `json:"name"`
					Personal *bool             `json:"personal"`
				} `json:"kinds"`
			} `json:"ledger"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	want := store.LedgerKinds()
	got := m.Provides.Ledger.Kinds
	if len(got) != len(want) || len(got) != 6 {
		t.Fatalf("%d kinds in module.json, %d in the store", len(got), len(want))
	}
	for i, k := range got {
		w := want[i]
		if k.Kind != w.Kind || k.Name["de"] != w.Name["de"] || k.Name["en"] != w.Name["en"] || len(k.Name) != 2 || k.Personal == nil || !*k.Personal {
			t.Errorf("kind %d: %+v, want %+v", i, k, w)
		}
	}
}
