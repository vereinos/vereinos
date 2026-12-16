package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/spenden/internal/fakecore"
	"github.com/vereinos/vereinos/modules/spenden/internal/printout"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

var memberC = pseudo("memberC")

// coreAddress is the address the fake core has for a member.
var coreAddress = &fakecore.Address{Street: "Hauptstr. 1", PostalCode: "09111", City: "Chemnitz"}

// readyClub saves club data, the backup and a notice, with memberA, B
// and C in the register, and returns the cookie of sub-kasse.
func (e *env) readyClub() *http.Cookie {
	e.t.Helper()
	e.core.SetMembers(1000, memberA, memberB, memberC)
	kasse := e.signIn("sub-kasse", allRights...)
	mustStatus(e.t, e.do(kasse, "PUT", "/api/settings", receiptSettings()), http.StatusOK)
	mustStatus(e.t, e.do(kasse, "POST", "/api/settings/backup-confirmed", map[string]any{"confirm": true}), http.StatusOK)
	mustStatus(e.t, e.do(kasse, "POST", "/api/exemptions", receiptExemption()), http.StatusCreated)
	return kasse
}

// give enters a donation of donorID on day and returns its ID; member
// asks the question of members.
func (e *env) give(cookie *http.Cookie, donorID string, member bool, day string, cents int64, method string) string {
	e.t.Helper()
	body := donation(donorID, member)
	body["received_on"], body["amount_cents"], body["method"] = day, cents, method
	w := e.do(cookie, "POST", "/api/donations", body)
	mustStatus(e.t, w, http.StatusCreated)
	return decodeBody[store.Donation](e.t, w).ID
}

// noSecrets fails if the log or the audit log holds a pseudonym or an
// address.
func (e *env) noSecrets(secrets ...string) {
	e.t.Helper()
	logs := e.logs.String()
	for _, s := range secrets {
		if strings.Contains(logs, s) {
			e.t.Errorf("log holds %q", s)
		}
		if n := e.query(`SELECT count(*) FROM audit WHERE object_id = ? OR detail = ? OR sub = ?`, s, s, s); n != int64(0) {
			e.t.Errorf("audit holds %q", s)
		}
	}
}

// TestRecipientFor: the address of a member from the core, or by hand
// when the core has none, refuses or fails (AK 2).
func TestRecipientFor(t *testing.T) {
	for _, tc := range []struct {
		name   string
		core   *fakecore.Address
		status int
		manual bool
		source string
		hint   string
		code   string
		reads  int64
	}{
		{"ok and by hand", coreAddress, 0, true, "CORE", "address_ignored", "", 1},
		{"ok", coreAddress, 0, false, "CORE", "", "", 1},
		{"unavailable and by hand", nil, 0, true, "MANUAL", "", "", 1},
		{"unavailable", nil, 0, false, "", "", "address_missing", 1},
		{"forbidden and by hand", coreAddress, http.StatusForbidden, true, "MANUAL", "", "", 0},
		{"forbidden", coreAddress, http.StatusForbidden, false, "", "", "address_missing", 0},
		{"core fails and by hand", coreAddress, http.StatusInternalServerError, true, "MANUAL", "", "", 0},
		{"core fails", coreAddress, http.StatusInternalServerError, false, "", "", "address_missing", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, "2026-11-24")
			kasse, id := e.readyForReceipts()
			e.core.SetAddress(memberA, tc.core)
			e.core.SetAddressStatus(tc.status)
			body := map[string]any{"donation_id": id}
			if tc.manual {
				body["recipient"] = manualAddress
			}
			w := e.do(kasse, "POST", "/api/receipts/preview", body)
			if tc.code != "" {
				wantError(t, w, http.StatusConflict, tc.code)
			} else {
				mustStatus(t, w, http.StatusOK)
				street := map[string]string{"CORE": "Hauptstr. 1", "MANUAL": "Lindenallee 7"}[tc.source]
				if w.Header().Get("X-Address-Source") != tc.source || w.Header().Get("X-Receipt-Hints") != tc.hint ||
					!strings.Contains(w.Body.String(), street) {
					t.Fatalf("%v %s", w.Header(), w.Body.String())
				}
				if tc.source == "CORE" && strings.Contains(w.Body.String(), "Lindenallee") {
					t.Fatal("address by hand on the page")
				}
			}
			if n := e.query(`SELECT count(*) FROM audit WHERE action = 'ADDRESS_READ_CORE' AND object_id = 'core' AND detail = '1' AND sub = 'sub-kasse'`); n != tc.reads {
				t.Fatalf("reads %v", n)
			}
			e.noSecrets(memberA, "Hauptstr", "Lindenallee")
		})
	}
}

// TestCollectiveReceiptAPI: one receipt over the open donations of a
// year; the copy is the page without footer (AK 3, AK 4).
func TestCollectiveReceiptAPI(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	kasse := e.readyClub()
	a := e.donor(kasse, map[string]any{"member": memberA}).ID
	e.give(kasse, a, true, "2026-11-01", 5000, "TRANSFER")
	e.give(kasse, a, true, "2026-02-01", 1000, "CASH")
	cancelled := e.give(kasse, a, true, "2026-03-01", 2000, "TRANSFER")
	mustStatus(t, e.do(kasse, "POST", "/api/donations/"+cancelled+"/cancel", map[string]any{"reason": "ENTRY_ERROR"}), http.StatusCreated)
	sponsored := donation(a, true)
	sponsored["consideration"] = true
	mustStatus(t, e.do(kasse, "POST", "/api/donations", sponsored), http.StatusCreated)
	e.give(kasse, a, true, "2025-12-31", 4000, "TRANSFER")
	body := map[string]any{"donor_id": a, "year": 2026, "recipient": manualAddress}
	w := e.do(kasse, "POST", "/api/receipts/collective/preview", body)
	mustStatus(t, w, http.StatusOK)
	for _, want := range []string{"Sammelbestätigung über Geldzuwendungen", "60,00 €", "sechzig Euro", "01.01.2026 – 31.12.2026", "Vorschau"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("preview lacks %q", want)
		}
	}
	if w.Header().Get("X-Address-Source") != "MANUAL" || e.query(`SELECT count(*) FROM receipts`) != int64(0) {
		t.Fatal("preview")
	}
	wantError(t, e.do(kasse, "POST", "/api/receipts/collective", body), http.StatusBadRequest, "unconfirmed")
	wantError(t, e.do(kasse, "POST", "/api/receipts/collective", map[string]any{"donor_id": a, "year": 26, "confirm": true, "liability_ack": true}),
		http.StatusBadRequest, "invalid")
	body["confirm"], body["liability_ack"] = true, true
	w = e.do(kasse, "POST", "/api/receipts/collective", body)
	mustStatus(t, w, http.StatusCreated)
	h := w.Header()
	if h.Get("X-Receipt-Number") != "2026-0001" || h.Get("Content-Security-Policy") != printout.CSP || h.Get("Cache-Control") != "no-store" ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Address-Source") != "MANUAL" {
		t.Fatalf("headers %v", h)
	}
	r, page, _, err := e.store.OpenReceipt(context.Background(), h.Get("X-Receipt-Id"))
	if err != nil || string(page) != footerless(t, w.Body.String()) || r.Kind != store.Collective || r.TotalCents != 6000 {
		t.Fatalf("copy %+v %v", r, err)
	}
	if n := e.query(`SELECT count(*) FROM receipt_prints WHERE receipt_id = ?`, r.ID); n != int64(1) {
		t.Fatal("the page did not count as printed")
	}
	wantError(t, e.do(kasse, "POST", "/api/receipts/collective", body), http.StatusConflict, "nothing_to_receipt")
	wantError(t, e.do(kasse, "POST", "/api/receipts/collective/preview", map[string]any{"donor_id": a, "year": 2024}), http.StatusConflict, "nothing_to_receipt")
	// A name with markup is text on the page.
	x := e.donor(kasse, external(`<script>alert(1)</script>`, "Weg 1", "09111", "Chemnitz")).ID
	e.give(kasse, x, false, "2026-05-01", 100, "CASH")
	e.give(kasse, x, false, "2026-06-01", 100, "CASH")
	w = e.do(kasse, "POST", "/api/receipts/collective/preview", map[string]any{"donor_id": x, "year": 2026})
	mustStatus(t, w, http.StatusOK)
	if strings.Contains(w.Body.String(), "<script") || !strings.Contains(w.Body.String(), "&lt;script&gt;") || w.Header().Get("X-Address-Source") != "DONOR" {
		t.Fatalf("not escaped: %s", w.Body.String())
	}
}

// TestRun: the preview names who lacks an address without any address;
// the run issues the others with numbers in a row, a second run what is
// left (AK 5, AK 6).
func TestRun(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	kasse := e.readyClub()
	ids := map[string]string{}
	for _, m := range []string{memberA, memberB, memberC} {
		ids[m] = e.donor(kasse, map[string]any{"member": m}).ID
	}
	e.give(kasse, ids[memberA], true, "2026-03-01", 1000, "TRANSFER")
	e.give(kasse, ids[memberB], true, "2026-03-01", 1000, "TRANSFER")
	e.give(kasse, ids[memberB], true, "2026-04-01", 2000, "TRANSFER")
	e.give(kasse, ids[memberC], true, "2026-05-01", 500, "TRANSFER")
	ext := e.donor(kasse, external("Erika Extern", "Weg 1", "09111", "Chemnitz")).ID
	e.give(kasse, ext, false, "2026-06-01", 700, "CASH")
	e.give(kasse, ext, false, "2026-07-01", 300, "CASH")
	e.core.SetAddress(memberA, coreAddress)
	audit := `SELECT count(*) FROM audit WHERE action != 'ADDRESS_READ_CORE'`
	before := e.query(audit)
	w := e.do(kasse, "POST", "/api/receipts/runs/preview", map[string]any{"year": 2026})
	mustStatus(t, w, http.StatusOK)
	type note struct {
		DonorID       string `json:"donor_id"`
		Kind          string `json:"kind"`
		AddressSource string `json:"address_source"`
		Name          string `json:"name"`
		Code          string `json:"code"`
	}
	preview := decodeBody[struct {
		Donors     int    `json:"donors"`
		Donations  int    `json:"donations"`
		TotalCents int64  `json:"total_cents"`
		Ready      []note `json:"ready"`
		Missing    []note `json:"missing"`
	}](t, w)
	if preview.Donors != 4 || preview.Donations != 6 || preview.TotalCents != 5500 || len(preview.Ready) != 2 || len(preview.Missing) != 2 {
		t.Fatalf("preview %s", w.Body.String())
	}
	for _, r := range preview.Ready {
		want := map[string]note{ids[memberA]: {Kind: "SINGLE_MONEY", AddressSource: "CORE"}, ext: {Kind: "COLLECTIVE", AddressSource: "DONOR"}}[r.DonorID]
		if r.Kind != want.Kind || r.AddressSource != want.AddressSource {
			t.Fatalf("ready %+v", r)
		}
	}
	for _, m := range preview.Missing {
		if (m.DonorID != ids[memberB] || m.Name != "Vorname1 Nachname1") && (m.DonorID != ids[memberC] || m.Name != "Vorname2 Nachname2") {
			t.Fatalf("missing %+v", m)
		}
	}
	for _, secret := range []string{"Hauptstr", "Weg 1", "09111", memberA} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatalf("preview holds %q", secret)
		}
	}
	if e.query(`SELECT count(*) FROM receipts`) != int64(0) || e.query(audit) != before ||
		!strings.Contains(e.do(kasse, "GET", "/api/settings", nil).Body.String(), `"next_numbers":{}`) {
		t.Fatal("preview saved something")
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'ADDRESS_READ_CORE' AND detail = '3'`); n != int64(1) {
		t.Fatalf("address reads %v", n)
	}
	type result struct {
		Issued []struct {
			ID      string `json:"id"`
			Number  string `json:"number"`
			DonorID string `json:"donor_id"`
			Kind    string `json:"kind"`
		} `json:"issued"`
		Skipped  []note `json:"skipped"`
		Warnings []note `json:"warnings"`
	}
	wantError(t, e.do(kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true}), http.StatusBadRequest, "unconfirmed")
	wantError(t, e.do(kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true, "liability_ack": true,
		"manual": map[string]any{ids[memberB]: map[string]any{"street": "S"}}}), http.StatusBadRequest, "invalid")
	w = e.do(kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true, "liability_ack": true,
		"manual": map[string]any{ids[memberB]: manualAddress, ext: manualAddress}})
	mustStatus(t, w, http.StatusOK)
	res := decodeBody[result](t, w)
	if len(res.Issued) != 3 || len(res.Skipped) != 1 || res.Skipped[0].DonorID != ids[memberC] || res.Skipped[0].Code != "address_missing" ||
		len(res.Warnings) != 1 || res.Warnings[0].DonorID != ext || res.Warnings[0].Code != "address_ignored" {
		t.Fatalf("run %s", w.Body.String())
	}
	for i, r := range res.Issued {
		if r.Number != store.ReceiptNumber(2026, i+1) {
			t.Fatalf("numbers %+v", res.Issued)
		}
		want := map[string]string{ids[memberA]: "SINGLE_MONEY", ids[memberB]: "COLLECTIVE", ext: "COLLECTIVE"}[r.DonorID]
		if r.Kind != want {
			t.Fatalf("kind %+v", r)
		}
	}
	if n := e.query(`SELECT count(*) FROM receipts WHERE address_source = 'CORE' AND kind = 'SINGLE_MONEY'`); n != int64(1) {
		t.Fatal("core address")
	}
	if e.query(`SELECT count(*) FROM receipt_prints`) != int64(0) {
		t.Fatal("a run counts as printed")
	}
	if res, err := e.store.VerifyChain(context.Background(), 2026); err != nil || res.State != store.ChainComplete {
		t.Fatalf("chain %+v %v", res, err)
	}
	w = e.do(kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true, "liability_ack": true,
		"manual": map[string]any{ids[memberC]: manualAddress}})
	mustStatus(t, w, http.StatusOK)
	if res = decodeBody[result](t, w); len(res.Issued) != 1 || res.Issued[0].Number != "2026-0004" || len(res.Skipped) != 0 {
		t.Fatalf("second run %s", w.Body.String())
	}
	w = e.do(kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true, "liability_ack": true})
	if res = decodeBody[result](t, w); len(res.Issued) != 0 {
		t.Fatalf("third run %s", w.Body.String())
	}
	e.noSecrets(memberA, memberB, memberC, "Hauptstr", "Lindenallee", "Weg 1")
	if !strings.Contains(e.logs.String(), `"msg":"receipt run","issued":3`) {
		t.Fatalf("log %s", e.logs.String())
	}
}

// TestRunLocked: a restore stops the run before any number (AK 6).
func TestRunLocked(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "restored_at")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnvAt(t, filepath.Join(dir, "spenden.db"), "2026-12-10", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker})
	kasse := e.readyClub()
	e.give(kasse, e.donor(kasse, map[string]any{"member": memberA}).ID, true, "2026-03-01", 1000, "TRANSFER")
	if err := os.WriteFile(marker, []byte("2026-12-01T02:00:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, e.do(kasse, "POST", "/api/receipts/runs/preview", map[string]any{"year": 2026}), http.StatusConflict, "restore_unconfirmed")
	wantError(t, e.do(kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true, "liability_ack": true,
		"manual": map[string]any{}}), http.StatusConflict, "restore_unconfirmed")
	if e.query(`SELECT count(*) FROM receipts`) != int64(0) {
		t.Fatal("number taken")
	}
}

// issueManual issues a receipt for donationID with the address by hand
// and returns its ID.
func (e *env) issueManual(cookie *http.Cookie, donationID string, extra map[string]any) string {
	e.t.Helper()
	body := issueBody(donationID)
	for k, v := range extra {
		body[k] = v
	}
	w := e.do(cookie, "POST", "/api/receipts", body)
	mustStatus(e.t, w, http.StatusCreated)
	return w.Header().Get("X-Receipt-Id")
}

// TestPrintAPI: the first print after a run is the original, every later
// one a second copy; the page before the footer is the copy (AK 9).
func TestPrintAPI(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	kasse := e.readyClub()
	for _, m := range []string{memberA, memberB} {
		e.give(kasse, e.donor(kasse, map[string]any{"member": m}).ID, true, "2026-03-01", 1000, "TRANSFER")
	}
	w := e.do(kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true, "liability_ack": true,
		"manual": map[string]any{e.donor(kasse, map[string]any{"member": memberA}).ID: manualAddress,
			e.donor(kasse, map[string]any{"member": memberB}).ID: manualAddress}})
	mustStatus(t, w, http.StatusOK)
	list, _ := e.store.Receipts(context.Background(), store.ReceiptFilter{Year: 2026})
	if len(list) != 2 {
		t.Fatalf("%d receipts", len(list))
	}
	w = e.do(kasse, "POST", "/api/receipts/print", map[string]any{"ids": []string{list[0].ID}, "confirm": true})
	mustStatus(t, w, http.StatusOK)
	body := w.Body.String()
	sum := sha256.Sum256([]byte(footerless(t, body)))
	if hex.EncodeToString(sum[:]) != list[0].SHA256 || !strings.Contains(body, "<footer><p>Nr. "+list[0].Number+" · Prüfwert ") ||
		strings.Contains(body, "Zweitschrift") || w.Header().Get("Content-Security-Policy") != printout.CSP {
		t.Fatalf("original %s", body)
	}
	w = e.do(kasse, "POST", "/api/receipts/print", map[string]any{"ids": []string{list[0].ID, list[1].ID}, "confirm": true})
	mustStatus(t, w, http.StatusOK)
	if body = w.Body.String(); !strings.Contains(body, "Zweitschrift · Nr. "+list[0].Number) || !strings.Contains(body, "<footer><p>Nr. "+list[1].Number) ||
		strings.Count(body, `<div class="sheet">`) != 2 {
		t.Fatalf("sheets %s", body)
	}
	if e.query(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_PRINTED'`) != int64(2) ||
		e.query(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_REPRINTED'`) != int64(1) {
		t.Fatal("audit")
	}
	many := make([]string, store.MaxPrints+1)
	for i := range many {
		many[i] = list[0].ID
	}
	wantError(t, e.do(kasse, "POST", "/api/receipts/print", map[string]any{"ids": many, "confirm": true}), http.StatusBadRequest, "invalid")
	wantError(t, e.do(kasse, "POST", "/api/receipts/print", map[string]any{"ids": []string{}, "confirm": true}), http.StatusBadRequest, "invalid")
	wantError(t, e.do(kasse, "POST", "/api/receipts/print", map[string]any{"ids": []string{list[0].ID}}), http.StatusBadRequest, "unconfirmed")
	mustStatus(t, e.do(kasse, "POST", "/api/receipts/"+list[1].ID+"/revoke", map[string]any{"reason": "Anschrift falsch", "confirm": true}), http.StatusOK)
	wantError(t, e.do(kasse, "POST", "/api/receipts/print", map[string]any{"ids": []string{list[0].ID, list[1].ID}, "confirm": true}), http.StatusConflict, "revoked")
}

// TestRevokeReplaceAPI: revocation with reason, once; the replacement of
// a revoked receipt of the same donor, once, names it (AK 7, AK 8).
func TestRevokeReplaceAPI(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	kasse := e.readyClub()
	a := e.donor(kasse, map[string]any{"member": memberA}).ID
	b := e.donor(kasse, map[string]any{"member": memberB}).ID
	da := e.give(kasse, a, true, "2026-03-01", 1000, "TRANSFER")
	db := e.give(kasse, b, true, "2026-03-01", 1000, "TRANSFER")
	first := e.issueManual(kasse, da, nil)
	other := e.issueManual(kasse, db, nil)
	revoke := func(id string, body map[string]any) *httptest.ResponseRecorder {
		return e.do(kasse, "POST", "/api/receipts/"+id+"/revoke", body)
	}
	wantError(t, revoke(first, map[string]any{"confirm": true}), http.StatusBadRequest, "invalid")
	wantError(t, revoke(first, map[string]any{"reason": "x"}), http.StatusBadRequest, "unconfirmed")
	wantError(t, revoke(store.NewUUID(), map[string]any{"reason": "x", "confirm": true}), http.StatusNotFound, "not_found")
	w := revoke(first, map[string]any{"reason": "Betrag falsch", "confirm": true})
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"hints":["reclaim_original"]`) || !strings.Contains(w.Body.String(), `"state":"REVOKED"`) ||
		!strings.Contains(w.Body.String(), `"number":"2026-0001"`) || strings.Contains(w.Body.String(), "Betrag falsch") {
		t.Fatalf("revoke %s", w.Body.String())
	}
	wantError(t, revoke(first, map[string]any{"reason": "x", "confirm": true}), http.StatusConflict, "already_revoked")
	if e.query(`SELECT count(*) FROM receipt_items WHERE receipt_id = ? AND active = 0`, first) != int64(1) ||
		e.query(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_REVOKED' AND object_id = ?`, first) != int64(1) {
		t.Fatal("items or audit")
	}
	replace := func(id string) map[string]any { return map[string]any{"replaces_id": id} }
	wantError(t, e.do(kasse, "POST", "/api/receipts", merge(issueBody(da), replace(other))), http.StatusConflict, "replace_invalid")
	mustStatus(t, revoke(other, map[string]any{"reason": "x", "confirm": true}), http.StatusOK)
	wantError(t, e.do(kasse, "POST", "/api/receipts", merge(issueBody(da), replace(other))), http.StatusConflict, "replace_invalid")
	wantError(t, e.do(kasse, "POST", "/api/receipts", merge(issueBody(da), replace(""))), http.StatusBadRequest, "invalid")
	w = e.do(kasse, "POST", "/api/receipts/preview", merge(issueBody(da), replace(first)))
	mustStatus(t, w, http.StatusOK)
	note := "Diese Bestätigung ersetzt die Bestätigung Nr. 2026-0001 vom 10.12.2026, die hiermit ungültig ist."
	if !strings.Contains(w.Body.String(), note) {
		t.Fatalf("preview %s", w.Body.String())
	}
	w = e.do(kasse, "POST", "/api/receipts", merge(issueBody(da), replace(first)))
	mustStatus(t, w, http.StatusCreated)
	if !strings.Contains(w.Body.String(), note) || w.Header().Get("X-Receipt-Number") != "2026-0003" {
		t.Fatalf("replacement %s", w.Body.String())
	}
	mustStatus(t, revoke(w.Header().Get("X-Receipt-Id"), map[string]any{"reason": "x", "confirm": true}), http.StatusOK)
	wantError(t, e.do(kasse, "POST", "/api/receipts", merge(issueBody(da), replace(first))), http.StatusConflict, "already_replaced")
	// The donation of a revoked receipt can be cancelled.
	mustStatus(t, e.do(kasse, "POST", "/api/donations/"+db+"/cancel", map[string]any{"reason": "ENTRY_ERROR"}), http.StatusCreated)
}

func merge(a, b map[string]any) map[string]any {
	for k, v := range b {
		a[k] = v
	}
	return a
}

// TestProofAPI: the simplified proof with its footer without number, its
// second copy and the exclusion of a receipt (AK 10).
func TestProofAPI(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	kasse := e.readyClub()
	a := e.donor(kasse, map[string]any{"member": memberA}).ID
	id := e.give(kasse, a, true, "2026-03-01", 30000, "DEBIT")
	w := e.do(kasse, "POST", "/api/simple-proofs/preview", map[string]any{"donation_id": id})
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "Vorschau") || !strings.Contains(w.Body.String(), "Vorname0 Nachname0") || e.query(`SELECT count(*) FROM simple_proofs`) != int64(0) {
		t.Fatalf("preview %s", w.Body.String())
	}
	wantError(t, e.do(kasse, "POST", "/api/simple-proofs", map[string]any{"donation_id": id}), http.StatusBadRequest, "unconfirmed")
	w = e.do(kasse, "POST", "/api/simple-proofs", map[string]any{"donation_id": id, "confirm": true})
	mustStatus(t, w, http.StatusCreated)
	proof := w.Header().Get("X-Proof-Id")
	body := w.Body.String()
	if !strings.Contains(body, "<footer><p>Prüfwert ") || strings.Contains(body, "Nr. 2026") || !strings.Contains(body, "300,00 €") ||
		w.Header().Get("Content-Security-Policy") != printout.CSP {
		t.Fatalf("proof %s", body)
	}
	if strings.Contains(e.dbText(), "Nachname0") {
		t.Fatal("name in plain text")
	}
	w = e.do(kasse, "POST", "/api/simple-proofs/"+proof+"/print", map[string]any{"confirm": true})
	mustStatus(t, w, http.StatusOK)
	if footerless(t, w.Body.String()) != footerless(t, body) || !strings.Contains(w.Body.String(), "<footer><p>Zweitschrift · Prüfwert ") {
		t.Fatalf("reprint %s", w.Body.String())
	}
	w = e.do(kasse, "GET", "/api/simple-proofs?year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"id":"`+proof+`"`) || strings.Contains(w.Body.String(), "Nachname") {
		t.Fatalf("list %s", w.Body.String())
	}
	wantError(t, e.do(kasse, "GET", "/api/simple-proofs?year=x", nil), http.StatusBadRequest, "invalid")
	wantError(t, e.do(kasse, "POST", "/api/receipts", issueBody(id)), http.StatusConflict, "already_proven")
	wantError(t, e.do(kasse, "POST", "/api/donations/"+id+"/cancel", map[string]any{"reason": "RETURNED"}), http.StatusConflict, "already_proven")
	deposit := e.give(kasse, a, true, "2026-04-02", 5000, "BANK_DEPOSIT")
	mustStatus(t, e.do(kasse, "POST", "/api/simple-proofs", map[string]any{"donation_id": deposit, "confirm": true}), http.StatusCreated)
	wantError(t, e.do(kasse, "POST", "/api/simple-proofs", map[string]any{"donation_id": id, "confirm": true}), http.StatusConflict, "already_proven")
	for _, tc := range []struct {
		cents  int64
		method string
		code   string
	}{
		{100, "CASH", "method_not_allowed"},
		{100, "OTHER", "method_not_allowed"},
		{30001, "TRANSFER", "over_limit"},
	} {
		d := e.give(kasse, a, true, "2026-04-01", tc.cents, tc.method)
		wantError(t, e.do(kasse, "POST", "/api/simple-proofs", map[string]any{"donation_id": d, "confirm": true}), http.StatusConflict, tc.code)
	}
	receipted := e.give(kasse, a, true, "2026-05-01", 100, "TRANSFER")
	e.issueManual(kasse, receipted, nil)
	wantError(t, e.do(kasse, "POST", "/api/simple-proofs/preview", map[string]any{"donation_id": receipted}), http.StatusConflict, "donation_receipted")
	wantError(t, e.do(kasse, "POST", "/api/simple-proofs/"+store.NewUUID()+"/print", map[string]any{"confirm": true}), http.StatusNotFound, "not_found")
	// Member export and erasure.
	exp := decodeBody[exportDoc[store.MemberExport]](t, e.vosCall("GET", "/vos/export?subject="+memberA+"&subject_kind=member"))
	if len(exp.Data.SimpleProofs) != 2 || exp.Data.SimpleProofs[0].HTML == nil || !strings.Contains(*exp.Data.SimpleProofs[0].HTML, "Vorname0 Nachname0") {
		t.Fatalf("export %+v", exp.Data.SimpleProofs)
	}
	w = e.vosCall("POST", "/vos/erase?subject="+memberA+"&subject_kind=member")
	if !strings.Contains(w.Body.String(), `"retained":["donations","donors","receipts","simple_proofs"]`) {
		t.Fatalf("erase %s", w.Body.String())
	}
	acc := decodeBody[exportDoc[store.AccountExport]](t, e.vosCall("GET", "/vos/export?subject=sub-kasse"))
	if len(acc.Data.ProofsIssued) != 2 {
		t.Fatalf("account %+v", acc.Data)
	}
}

// TestNumbersAPI: the list of numbers as JSON and to print, without
// names, addresses or reasons (AK 11).
func TestNumbersAPI(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	kasse := e.readyClub()
	a := e.donor(kasse, map[string]any{"member": memberA}).ID
	d := e.give(kasse, a, true, "2026-03-01", 1000, "TRANSFER")
	first := e.issueManual(kasse, d, nil)
	mustStatus(t, e.do(kasse, "POST", "/api/receipts/"+first+"/revoke", map[string]any{"reason": "Geheimer Grund", "confirm": true}), http.StatusOK)
	e.issueManual(kasse, d, map[string]any{"replaces_id": first})
	reader := e.signIn("sub-read", RightRead)
	w := e.do(reader, "GET", "/api/receipts/numbers?year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	body := w.Body.String()
	for _, want := range []string{`"number":"2026-0001"`, `"state":"REVOKED"`, `"replaced_by":"2026-0002"`, `"replaces":"2026-0001"`, `"state":"complete"`} {
		if !strings.Contains(body, want) {
			t.Errorf("list lacks %s: %s", want, body)
		}
	}
	w = e.do(reader, "GET", "/api/receipts/numbers/print?year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	page := w.Body.String()
	if !strings.Contains(page, "Nummernliste der Zuwendungsbestätigungen 2026") || !strings.Contains(page, "widerrufen") ||
		w.Header().Get("Content-Security-Policy") != printout.CSP {
		t.Fatalf("page %s", page)
	}
	for _, secret := range []string{"Nachname", "Lindenallee", "Geheimer Grund", memberA, a} {
		if strings.Contains(body, secret) || strings.Contains(page, secret) {
			t.Errorf("list holds %q", secret)
		}
	}
	wantError(t, e.do(reader, "GET", "/api/receipts/numbers", nil), http.StatusBadRequest, "invalid")
	wantError(t, e.do(reader, "GET", "/api/receipts/numbers/print?year=26", nil), http.StatusBadRequest, "invalid")
}

// TestS2bRights: every new route without a session 401, without its
// right 403, with it not refused; writes need the Origin (AK 12).
func TestS2bRights(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	id := store.NewUUID()
	for _, tc := range []struct {
		method, target string
		right          string
		body           any
	}{
		{"POST", "/api/receipts/collective/preview", RightConfirm, map[string]any{"donor_id": id, "year": 2026}},
		{"POST", "/api/receipts/collective", RightConfirm, map[string]any{"donor_id": id, "year": 2026, "confirm": true, "liability_ack": true}},
		{"POST", "/api/receipts/runs/preview", RightConfirm, map[string]any{"year": 2026}},
		{"POST", "/api/receipts/runs", RightConfirm, map[string]any{"year": 2026, "confirm": true, "liability_ack": true}},
		{"POST", "/api/receipts/print", RightConfirm, map[string]any{"ids": []string{id}, "confirm": true}},
		{"POST", "/api/receipts/" + id + "/revoke", RightConfirm, map[string]any{"reason": "x", "confirm": true}},
		{"GET", "/api/receipts/numbers?year=2026", RightRead, nil},
		{"GET", "/api/receipts/numbers/print?year=2026", RightRead, nil},
		{"POST", "/api/simple-proofs/preview", RightConfirm, map[string]any{"donation_id": id}},
		{"POST", "/api/simple-proofs", RightConfirm, map[string]any{"donation_id": id, "confirm": true}},
		{"POST", "/api/simple-proofs/" + id + "/print", RightConfirm, map[string]any{"confirm": true}},
		{"GET", "/api/simple-proofs", RightRead, nil},
	} {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			wantError(t, e.do(nil, tc.method, tc.target, tc.body), http.StatusUnauthorized, "unauthorized")
			var others []string
			for _, r := range allRights {
				if r != tc.right {
					others = append(others, r)
				}
			}
			wantError(t, e.do(e.signIn("sub-other", others...), tc.method, tc.target, tc.body), http.StatusForbidden, "forbidden")
			with := []string{tc.right}
			if tc.right != RightRead {
				with = append(with, RightRead)
			}
			if w := e.do(e.signIn("sub-right", with...), tc.method, tc.target, tc.body); w.Code == http.StatusUnauthorized || w.Code == http.StatusForbidden {
				t.Errorf("with %s: %d", tc.right, w.Code)
			}
			if tc.method == "POST" {
				wantError(t, e.doOrigin(e.signIn("sub-right", allRights...), "https://evil.example", tc.method, tc.target, tc.body), http.StatusForbidden, "forbidden")
			}
		})
	}
}

// TestRunSkipsMissing: donors without an address do not keep later ones
// out of a run that is cut at its limit.
func TestRunSkipsMissing(t *testing.T) {
	old := runLimit
	runLimit = 1
	t.Cleanup(func() { runLimit = old })
	e := newEnv(t, "2026-12-10")
	kasse := e.readyClub()
	for _, m := range []string{memberA, memberB, memberC} {
		e.give(kasse, e.donor(kasse, map[string]any{"member": m}).ID, true, "2026-03-01", 1000, "TRANSFER")
	}
	e.core.SetAddress(memberB, coreAddress)
	e.core.SetAddress(memberC, coreAddress)
	type result struct {
		Issued    []struct{ Number string } `json:"issued"`
		Remaining int                       `json:"remaining"`
	}
	run := func() result {
		w := e.do(kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true, "liability_ack": true})
		mustStatus(t, w, http.StatusOK)
		return decodeBody[result](t, w)
	}
	first := run()
	second := run()
	third := run()
	if len(first.Issued) != 1 || len(second.Issued) != 1 || len(third.Issued) != 0 || third.Remaining != 0 {
		t.Fatalf("%+v %+v %+v", first, second, third)
	}
}
