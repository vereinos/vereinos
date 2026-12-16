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

	"github.com/vereinos/vereinos/modules/spenden/internal/store"
	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

// ledgerData enters donations in 2025 and 2026 with a revision, a
// cancellation to zero (reverses), a return (refund) and an earmark, by
// an external donor and a member, and returns every value of them that
// must not leave the module.
func (e *env) ledgerData() []string {
	e.t.Helper()
	kasse := e.signIn("sub-kasse", allRights...)
	ext := e.donor(kasse, external("Erika Extern", "Weg 1", "09111", "Chemnitz"))
	e.core.SetMembers(1000, memberA)
	mem := e.donor(kasse, map[string]any{"member": memberA})
	secrets := []string{ext.ID, mem.ID, memberA, "Erika", "Extern", "Weg 1", "09111", "Chemnitz", "sub-kasse", "Jugendfahrt"}
	give := func(donorID string, member bool, day, method string, cents int, earmark string) string {
		e.t.Helper()
		d := donation(donorID, member)
		d["received_on"], d["method"], d["amount_cents"] = day, method, cents
		if earmark != "" {
			d["earmark"] = earmark
		}
		w := e.do(kasse, "POST", "/api/donations", d)
		mustStatus(e.t, w, http.StatusCreated)
		id := decodeBody[store.Donation](e.t, w).ID
		secrets = append(secrets, id)
		return id
	}
	cancel := func(id, reason string) {
		e.t.Helper()
		w := e.do(kasse, "POST", "/api/donations/"+id+"/cancel", map[string]any{"reason": reason})
		mustStatus(e.t, w, http.StatusCreated)
		secrets = append(secrets, decodeBody[store.Donation](e.t, w).ID)
	}
	give(ext.ID, false, "2025-06-01", "TRANSFER", 5000, "Jugendfahrt nach Prag")
	give(ext.ID, false, "2026-11-01", "TRANSFER", 3000, "")
	give(mem.ID, true, "2026-11-01", "TRANSFER", 1234, "")
	cancel(give(mem.ID, true, "2026-11-02", "CASH", 1000, ""), "ENTRY_ERROR")
	cancel(give(ext.ID, false, "2026-11-03", "DEBIT", 2000, "Jugendfahrt"), "RETURNED")
	give(mem.ID, true, "2026-11-04", "BANK_DEPOSIT", 700, "")
	give(ext.ID, false, "2026-11-04", "OTHER", 800, "")
	return secrets
}

func ledgerKinds() []string {
	var out []string
	for _, k := range store.LedgerKinds() {
		out = append(out, k.Kind)
	}
	return out
}

// TestLedgerConformance: GET /vos/ledger and /vos/ledger/ids pass the
// checks of the SDK for both years of the test data (S7-i AK 3).
func TestLedgerConformance(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.ledgerData()
	raw := func(method, target, authorization string) *http.Response {
		r := httptest.NewRequest(method, target, nil)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		return e.serve(r).Result()
	}
	call := func(method, target string) *http.Response { return e.vosCall(method, target).Result() }
	for _, year := range []int{2025, 2026} {
		conformtest.Ledger(t, call, conformtest.LedgerOptions{ModuleID: moduleID, Kinds: ledgerKinds(), Year: year,
			Raw: raw, Issuer: issuer, Kid: e.core.Key().Kid})
	}
	w := e.vosCall("GET", conformtest.LedgerTarget(0, vosconform.MaxLedgerPage))
	mustStatus(t, w, http.StatusOK)
	var page struct {
		Head    int64 `json:"head"`
		Entries []struct {
			Rev      int    `json:"rev"`
			Kind     string `json:"kind"`
			Reverses string `json:"reverses"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	var revision, reversal, refund bool
	for _, x := range page.Entries {
		revision = revision || x.Rev > 1
		reversal = reversal || x.Reverses != ""
		refund = refund || strings.HasPrefix(x.Kind, "donations.refund.")
	}
	if !revision || !reversal || !refund {
		t.Fatalf("test data lack a revision, a reversal or a refund: %s", w.Body.String())
	}
	if page.Head != int64(len(page.Entries)) {
		t.Fatalf("head %d, %d entries", page.Head, len(page.Entries))
	}
}

// TestLedgerNoIdentifiers: no answer of the feed holds a donor, a
// pseudonym, a name, an earmark, a donation or a payment method key; CASH
// only as account_hint (S7-i AK 8).
func TestLedgerNoIdentifiers(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	secrets := e.ledgerData()
	secrets = append(secrets, "TRANSFER", "DEBIT", "BANK_DEPOSIT", `"OTHER"`, `"earmark"`, `"method"`, `"donor`, `"member`)
	for _, target := range []string{conformtest.LedgerTarget(0, vosconform.MaxLedgerPage),
		conformtest.LedgerIDsTarget(2026, 0, vosconform.MaxLedgerIDsPage), conformtest.LedgerIDsTarget(2025, 0, vosconform.MaxLedgerIDsPage)} {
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
				if s, ok := v.(string); ok && field != "account_hint" && strings.Contains(s, "CASH") {
					t.Errorf("%s: %s holds CASH", target, field)
				}
			}
		}
	}
	if strings.Contains(e.logs.String(), "Geldspenden") {
		t.Fatal("the log holds a text of the feed")
	}
}

// TestLedgerParams: wrong parameters 400 invalid before anything else, the
// limits those of the SDK.
func TestLedgerParams(t *testing.T) {
	if maxLedgerPage != vosconform.MaxLedgerPage || maxLedgerIDsPage != vosconform.MaxLedgerIDsPage || maxLedgerSeq != vosconform.MaxLedgerSeq {
		t.Fatal("limits differ from vosconform")
	}
	e := newEnv(t, "2026-11-24")
	for _, target := range []string{
		"/vos/ledger", "/vos/ledger?after=0", "/vos/ledger?limit=1", "/vos/ledger?after=+1&limit=1", "/vos/ledger?after=0&after=1&limit=1",
		"/vos/ledger?after=0&limit=1x", "/vos/ledger?after=9007199254740992&limit=1", "/vos/ledger?after=0&limit=",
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
}

// TestLedgerRestore: while a restore waits for its confirmation both
// endpoints answer 503 unavailable; afterwards with a new epoch and the
// same entries (S7-i AK 10).
func TestLedgerRestore(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "restored_at")
	if err := os.WriteFile(marker, []byte("2026-11-20T02:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnvAt(t, filepath.Join(dir, "spenden.db"), "2026-11-24", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker})
	e.ledgerData()
	for _, target := range []string{conformtest.LedgerTarget(0, 200), conformtest.LedgerIDsTarget(2026, 0, 2000)} {
		wantError(t, e.vosCall("GET", target), http.StatusServiceUnavailable, "unavailable")
	}
	ctx := context.Background()
	before, err := e.store.Ledger(ctx, 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.AckRestore(ctx, "2026-11-20T02:00:00Z", map[int]int{2026: 1}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	w := e.vosCall("GET", conformtest.LedgerTarget(0, 200))
	mustStatus(t, w, http.StatusOK)
	var after struct {
		Epoch   string              `json:"epoch"`
		Head    int64               `json:"head"`
		Entries []store.LedgerEntry `json:"entries"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	if after.Epoch == before.Epoch || after.Head != before.Head || len(after.Entries) != len(before.Entries) {
		t.Fatalf("before %+v after %+v", before, after)
	}
	for i := range after.Entries {
		a, b := after.Entries[i], before.Entries[i]
		if a.Seq != b.Seq || a.ID != b.ID || a.Rev != b.Rev || a.AmountCents != b.AmountCents || a.Text != b.Text {
			t.Fatalf("entry %d changed: %+v %+v", i, b, a)
		}
	}
	mustStatus(t, e.vosCall("GET", conformtest.LedgerIDsTarget(2026, 0, 2000)), http.StatusOK)
}

// TestLedgerEraseKeepsFeed: /vos/erase of the member and the account and
// purging donations leave head and entries as they are (S7-i AK 11).
func TestLedgerEraseKeepsFeed(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.ledgerData()
	read := func() string {
		t.Helper()
		w := e.vosCall("GET", conformtest.LedgerTarget(0, 200))
		mustStatus(t, w, http.StatusOK)
		return w.Body.String()
	}
	before := read()
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+memberA+"&subject_kind=member"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	if _, _, err := e.store.PurgeDonations(context.Background()); err != nil {
		t.Fatal(err)
	}
	if after := read(); after != before {
		t.Fatalf("feed changed:\n%s\n%s", before, after)
	}
}

// TestManifestLedger: module.json lists exactly the kinds of the store,
// with their names, all personal (S7-i AK 1).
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
	if len(got) != len(want) {
		t.Fatalf("%d kinds in module.json, %d in the store", len(got), len(want))
	}
	for i, k := range got {
		w := want[i]
		if k.Kind != w.Kind || k.Name["de"] != w.Name["de"] || k.Name["en"] != w.Name["en"] || len(k.Name) != 2 || k.Personal == nil || !*k.Personal {
			t.Errorf("kind %d: %+v, want %+v", i, k, w)
		}
	}
}
