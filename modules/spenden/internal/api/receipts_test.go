package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/spenden/internal/printout"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// receiptSettings is validSettings with the answer on fee_clause.
func receiptSettings() map[string]any {
	s := validSettings()
	s["fee_clause"] = true
	return s
}

// receiptExemption is a Freistellung valid in 2026, with period_to.
func receiptExemption() map[string]any {
	return map[string]any{"kind": "FREISTELLUNG", "office": "Chemnitz-Süd", "issued_on": "2025-03-15", "period_to": 2023,
		"purposes": []string{"des Sports"}}
}

var manualAddress = map[string]any{"street": "Lindenallee 7", "postcode": "09112", "city": "Chemnitz"}

// issueBody is a POST /api/receipts for donationID with the address of a
// member by hand.
func issueBody(donationID string) map[string]any {
	return map[string]any{"donation_id": donationID, "recipient": manualAddress, "confirm": true, "liability_ack": true}
}

// readyForReceipts saves club data, the backup and a notice, enters a
// donation of memberA and returns the cookie of sub-kasse and the
// donation.
func (e *env) readyForReceipts() (*http.Cookie, string) {
	e.t.Helper()
	kasse := e.signIn("sub-kasse", allRights...)
	mustStatus(e.t, e.do(kasse, "PUT", "/api/settings", receiptSettings()), http.StatusOK)
	mustStatus(e.t, e.do(kasse, "POST", "/api/settings/backup-confirmed", map[string]any{"confirm": true}), http.StatusOK)
	mustStatus(e.t, e.do(kasse, "POST", "/api/exemptions", receiptExemption()), http.StatusCreated)
	return kasse, e.memberDonation(kasse, memberA)
}

// memberDonation enters a donation of member (in the register) and
// returns its ID.
func (e *env) memberDonation(cookie *http.Cookie, member string) string {
	e.t.Helper()
	e.core.SetMembers(1000, memberA, memberB)
	d := e.donor(cookie, map[string]any{"member": member})
	w := e.do(cookie, "POST", "/api/donations", donation(d.ID, true))
	mustStatus(e.t, w, http.StatusCreated)
	return decodeBody[store.Donation](e.t, w).ID
}

// footerless is the page of an answer without its footer.
func footerless(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, "<footer>")
	if i < 0 {
		t.Fatalf("no footer: %s", body)
	}
	return body[:i]
}

var nonceLine = regexp.MustCompile(`<meta name="vos-nonce" content="[0-9a-f]{32}">\n`)

// withoutNonce is a page without its nonce: the preview has none.
func withoutNonce(page string) string { return nonceLine.ReplaceAllString(page, "") }

// TestIssueReceipt: a member with an address by hand gets 2026-0001 with
// footer; the copy is sealed and opens to the page without footer (AK 2,
// AK 8).
func TestIssueReceipt(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse, id := e.readyForReceipts()
	w := e.do(kasse, "POST", "/api/receipts", issueBody(id))
	mustStatus(t, w, http.StatusCreated)
	h := w.Header()
	if h.Get("X-Receipt-Number") != "2026-0001" || h.Get("X-Receipt-Id") == "" || h.Get("Content-Type") != "text/html; charset=utf-8" ||
		h.Get("Content-Security-Policy") != printout.CSP || h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers %v", h)
	}
	body := w.Body.String()
	for _, want := range []string{"Vorname0 Nachname0", "Lindenallee 7", "50,00 €", "fünfzig Euro", "01.11.2026", "Nr. 2026-0001 · Prüfwert "} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if text := e.dbText(); strings.Contains(text, "Nachname0") || strings.Contains(text, "Lindenallee") {
		t.Fatal("name or street in the database in plain text")
	}
	r, page, rec, err := e.store.OpenReceipt(context.Background(), h.Get("X-Receipt-Id"))
	if err != nil || string(page) != footerless(t, body) || rec.Name != "Vorname0 Nachname0" || rec.Address.Street != "Lindenallee 7" {
		t.Fatalf("copy %v %+v", err, rec)
	}
	if !strings.Contains(body, "Prüfwert "+r.SHA256[:12]) || r.AddressSource != store.AddressManual {
		t.Fatalf("receipt %+v", r)
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_ISSUED' AND sub = 'sub-kasse' AND object_id = ?`, r.ID); n != int64(1) {
		t.Fatalf("audit %v", n)
	}
	if n := e.query(`SELECT count(*) FROM donations WHERE id = ? AND retain_until = '2036-12-31'`, id); n != int64(1) {
		t.Fatal("donation period")
	}
	if n := e.query(`SELECT count(*) FROM donors WHERE member = ? AND retain_until = '2036-12-31'`, memberA); n != int64(1) {
		t.Fatal("donor period")
	}
	// The member's address is not kept at the donor.
	if n := e.query(`SELECT count(*) FROM donors WHERE ext_address_enc IS NOT NULL`); n != int64(0) {
		t.Fatal("address at the donor")
	}
	w = e.do(kasse, "GET", "/api/receipts?year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	list := w.Body.String()
	if !strings.Contains(list, `"number":"2026-0001"`) || !strings.Contains(list, `"sha256_prefix":"`+r.SHA256[:12]+`"`) ||
		strings.Contains(list, "Nachname") || strings.Contains(list, "Lindenallee") || strings.Contains(list, r.SHA256) {
		t.Fatalf("list %s", list)
	}
	wantError(t, e.do(kasse, "GET", "/api/receipts?year=26", nil), http.StatusBadRequest, "invalid")
	// The donation names its receipt, so the UI need not guess.
	w = e.do(kasse, "GET", "/api/donations?year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	if want := `"covered":{"kind":"receipt","id":"` + r.ID + `","number":"2026-0001"}`; !strings.Contains(w.Body.String(), want) {
		t.Fatalf("donations %s", w.Body)
	}
	// Consequences: no cancellation, no deletion of the notice (AK 10).
	wantError(t, e.do(kasse, "POST", "/api/donations/"+id+"/cancel", map[string]any{"reason": "ENTRY_ERROR"}), http.StatusConflict, "donation_receipted")
	wantError(t, e.do(kasse, "DELETE", "/api/exemptions/"+r.ExemptionID, nil), http.StatusConflict, "in_use")
	// The settings name the next number.
	w = e.do(kasse, "GET", "/api/settings", nil)
	if !strings.Contains(w.Body.String(), `"next_numbers":{"2026":2}`) || !strings.Contains(w.Body.String(), `"fee_clause":true`) {
		t.Fatalf("settings %s", w.Body.String())
	}
}

// TestIssueExternal: an external donor's sealed address; a recipient by
// hand is refused, a donor without address is address_missing.
func TestIssueExternal(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse, member := e.readyForReceipts()
	give := func(body map[string]any) string {
		d := e.donor(kasse, body)
		w := e.do(kasse, "POST", "/api/donations", donation(d.ID, false))
		mustStatus(t, w, http.StatusCreated)
		return decodeBody[store.Donation](t, w).ID
	}
	with := give(external("Erika Extern", "Weg 1", "09111", "Chemnitz"))
	without := give(map[string]any{"name": "Otto Ohne"})
	wantError(t, e.do(kasse, "POST", "/api/receipts", issueBody(with)), http.StatusBadRequest, "invalid")
	body := issueBody(without)
	delete(body, "recipient")
	wantError(t, e.do(kasse, "POST", "/api/receipts", body), http.StatusConflict, "address_missing")
	body = issueBody(member)
	delete(body, "recipient")
	wantError(t, e.do(kasse, "POST", "/api/receipts", body), http.StatusConflict, "address_missing")
	body = issueBody(with)
	delete(body, "recipient")
	w := e.do(kasse, "POST", "/api/receipts", body)
	mustStatus(t, w, http.StatusCreated)
	if !strings.Contains(w.Body.String(), "Erika Extern") || !strings.Contains(w.Body.String(), "Weg 1") {
		t.Fatalf("page %s", w.Body.String())
	}
	_, _, _, err := e.store.OpenReceipt(context.Background(), w.Header().Get("X-Receipt-Id"))
	if err != nil {
		t.Fatal(err)
	}
	if n := e.query(`SELECT count(*) FROM receipts WHERE address_source = 'DONOR'`); n != int64(1) {
		t.Fatal("source")
	}
	// The name of a member comes from the register; without the core no receipt.
	e.withDirectory(nil)
	wantError(t, e.do(kasse, "POST", "/api/receipts", issueBody(member)), http.StatusServiceUnavailable, "core_unavailable")
}

// TestReceiptLocks: every lock of issuing in the order of the README, one
// case per code, by lifting one after the other (AK 5).
func TestReceiptLocks(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "restored_at")
	if err := os.WriteFile(marker, []byte("2026-11-20T02:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnvAt(t, filepath.Join(dir, "spenden.db"), "2026-11-24", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker})
	kasse := e.signIn("sub-kasse", allRights...)
	id := e.memberDonation(kasse, memberA)
	issue := func() *httptest.ResponseRecorder { return e.do(kasse, "POST", "/api/receipts", issueBody(id)) }
	wantError(t, e.do(e.signIn("sub-read", RightRead, RightManage, RightSetup), "POST", "/api/receipts", issueBody(id)), http.StatusForbidden, "forbidden")
	wantError(t, e.do(kasse, "POST", "/api/receipts", map[string]any{"donation_id": id, "x": 1}), http.StatusBadRequest, "invalid")
	wantError(t, e.do(kasse, "POST", "/api/receipts", map[string]any{"donation_id": id, "recipient": map[string]any{"street": "S"},
		"confirm": true, "liability_ack": true}), http.StatusBadRequest, "invalid")
	wantError(t, e.do(kasse, "POST", "/api/receipts", map[string]any{"donation_id": id, "recipient": manualAddress, "confirm": true}),
		http.StatusBadRequest, "unconfirmed")
	wantError(t, e.do(kasse, "POST", "/api/receipts", map[string]any{"donation_id": id, "recipient": manualAddress, "liability_ack": true}),
		http.StatusBadRequest, "unconfirmed")
	wantError(t, issue(), http.StatusConflict, "restore_unconfirmed")
	// Entering goes on during the lock.
	e.memberDonation(kasse, memberB)
	mustStatus(t, e.do(kasse, "POST", "/api/receipts/restore-ack", map[string]any{"restored_at": "2026-11-20T02:00:00Z",
		"next_numbers": map[string]int{"2026": 1}, "confirm": true}), http.StatusOK)
	wantError(t, issue(), http.StatusConflict, "backup_unconfirmed")
	wantError(t, e.do(kasse, "POST", "/api/settings/backup-confirmed", map[string]any{}), http.StatusBadRequest, "unconfirmed")
	mustStatus(t, e.do(kasse, "POST", "/api/settings/backup-confirmed", map[string]any{"confirm": true}), http.StatusOK)
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'SETTINGS_CHANGED' AND detail = 'BACKUP_CONFIRMED'`); n != int64(1) {
		t.Fatalf("audit %v", n)
	}
	wantError(t, issue(), http.StatusConflict, "settings_incomplete")
	mustStatus(t, e.do(kasse, "PUT", "/api/settings", validSettings()), http.StatusOK)
	wantError(t, issue(), http.StatusConflict, "settings_incomplete") // fee_clause not answered
	mustStatus(t, e.do(kasse, "PUT", "/api/settings", receiptSettings()), http.StatusOK)
	wantError(t, issue(), http.StatusConflict, "exemption_expired") // none
	mustStatus(t, e.do(kasse, "POST", "/api/exemptions", validExemption()), http.StatusCreated)
	wantError(t, issue(), http.StatusConflict, "exemption_expired") // 2021: expired
	incomplete := receiptExemption()
	delete(incomplete, "period_to")
	incomplete["issued_on"] = "2025-03-14"
	mustStatus(t, e.do(kasse, "POST", "/api/exemptions", incomplete), http.StatusCreated)
	wantError(t, issue(), http.StatusConflict, "exemption_incomplete")
	mustStatus(t, e.do(kasse, "POST", "/api/exemptions", receiptExemption()), http.StatusCreated)
	wantError(t, e.do(kasse, "POST", "/api/receipts", issueBody("00000000-0000-4000-8000-000000000000")), http.StatusNotFound, "not_found")
	sponsored := donation(e.donor(kasse, map[string]any{"member": memberB}).ID, true)
	sponsored["consideration"] = true
	w := e.do(kasse, "POST", "/api/donations", sponsored)
	mustStatus(t, w, http.StatusCreated)
	wantError(t, e.do(kasse, "POST", "/api/receipts", issueBody(decodeBody[store.Donation](t, w).ID)), http.StatusConflict, "not_receiptable")
	mustStatus(t, issue(), http.StatusCreated)
	wantError(t, issue(), http.StatusConflict, "donation_receipted")
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+memberA+"&subject_kind=member"), http.StatusOK)
	wantError(t, issue(), http.StatusConflict, "donor_blocked")
}

// TestReceiptKeyLocks: without the data key 503 key_unavailable, with
// another 409 key_changed, before backup_unconfirmed (AK 5).
func TestReceiptKeyLocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spenden.db")
	first := newEnvAt(t, path, "2026-11-24", store.Options{Key: dataKey(t, 1)})
	_, id := first.readyForReceipts()
	first.store.Close()
	for _, tc := range []struct {
		opts   store.Options
		status int
		code   string
	}{
		{store.Options{}, http.StatusServiceUnavailable, "key_unavailable"},
		{store.Options{Key: dataKey(t, 2)}, http.StatusConflict, "key_changed"},
	} {
		e := newEnvAt(t, path, "2026-11-24", tc.opts)
		kasse := e.signIn("sub-kasse", allRights...)
		wantError(t, e.do(kasse, "POST", "/api/receipts", issueBody(id)), tc.status, tc.code)
		wantError(t, e.do(kasse, "POST", "/api/receipts/preview", issueBody(id)), tc.status, tc.code)
		e.store.Close()
	}
}

// TestPreviewReceipt: the same page with the note of a preview and no
// number; nothing is saved (AK 9).
func TestPreviewReceipt(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse, id := e.readyForReceipts()
	const auditRows = `SELECT count(*) FROM audit WHERE action != 'ADDRESS_READ_CORE'`
	audit := e.query(auditRows)
	w := e.do(kasse, "POST", "/api/receipts/preview", map[string]any{"donation_id": id, "recipient": manualAddress})
	mustStatus(t, w, http.StatusOK)
	preview := w.Body.String()
	if !strings.Contains(preview, "<footer><p>Vorschau – keine Zuwendungsbestätigung</p></footer>") || strings.Contains(preview, "Prüfwert") ||
		w.Header().Get("X-Receipt-Number") != "" || w.Header().Get("Content-Security-Policy") != printout.CSP {
		t.Fatalf("preview %v %s", w.Header(), preview)
	}
	if e.query(`SELECT count(*) FROM receipts`) != int64(0) || e.query(auditRows) != audit {
		t.Fatal("preview saved something")
	}
	if !strings.Contains(e.do(kasse, "GET", "/api/settings", nil).Body.String(), `"next_numbers":{}`) {
		t.Fatal("next number changed")
	}
	w = e.do(kasse, "POST", "/api/receipts", issueBody(id))
	mustStatus(t, w, http.StatusCreated)
	if withoutNonce(footerless(t, w.Body.String())) != footerless(t, preview) {
		t.Fatal("preview and receipt differ")
	}
	wantError(t, e.do(kasse, "POST", "/api/receipts/preview", map[string]any{"donation_id": id, "recipient": manualAddress}),
		http.StatusConflict, "donation_receipted")
	// The full address of an external donor in a preview is logged as
	// ADDRESS_SHOWN; still no receipt and no number.
	d := e.donor(kasse, external("Erika Extern", "Weg 1", "09111", "Chemnitz"))
	w = e.do(kasse, "POST", "/api/donations", donation(d.ID, false))
	mustStatus(t, w, http.StatusCreated)
	receipts, next := e.query(`SELECT count(*) FROM receipts`), e.do(kasse, "GET", "/api/settings", nil).Body.String()
	w = e.do(kasse, "POST", "/api/receipts/preview", map[string]any{"donation_id": decodeBody[store.Donation](t, w).ID})
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "Weg 1") {
		t.Fatalf("preview %s", w.Body.String())
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'ADDRESS_SHOWN' AND object_id = ? AND sub = 'sub-kasse'`, d.ID); n != int64(1) {
		t.Fatalf("ADDRESS_SHOWN %v", n)
	}
	if e.query(`SELECT count(*) FROM receipts`) != receipts || !strings.Contains(next, `"next_numbers":{"2026":2}`) ||
		!strings.Contains(e.do(kasse, "GET", "/api/settings", nil).Body.String(), `"next_numbers":{"2026":2}`) {
		t.Fatal("preview of an external donor saved a receipt or took a number")
	}
}

// TestRestoreAck: wrong time, a missing year or a number below MAX+1 are
// invalid; a valid one sets the next number (AK 6).
func TestRestoreAck(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "restored_at")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnvAt(t, filepath.Join(dir, "spenden.db"), "2026-11-24", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker})
	kasse, id := e.readyForReceipts()
	mustStatus(t, e.do(kasse, "POST", "/api/receipts", issueBody(id)), http.StatusCreated)
	if err := os.WriteFile(marker, []byte("2025-12-30T23:30:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := e.do(kasse, "GET", "/api/settings", nil)
	if !strings.Contains(w.Body.String(), `"restore_pending":true`) || !strings.Contains(w.Body.String(), `"restored_at":"2025-12-30T23:30:00Z"`) {
		t.Fatalf("settings %s", w.Body.String())
	}
	second := e.memberDonation(kasse, memberB)
	wantError(t, e.do(kasse, "POST", "/api/receipts", issueBody(second)), http.StatusConflict, "restore_unconfirmed")
	ack := func(at string, next map[string]int, confirm bool) *httptest.ResponseRecorder {
		return e.do(kasse, "POST", "/api/receipts/restore-ack", map[string]any{"restored_at": at, "next_numbers": next, "confirm": confirm})
	}
	// 2025-12-30T23:30Z is 31.12.2025 in Berlin: 2025 and 2026 are asked for.
	for _, tc := range []struct {
		at   string
		next map[string]int
	}{
		{"2025-12-30T23:00:00Z", map[string]int{"2025": 1, "2026": 5}},
		{"2025-12-30T23:30:00Z", map[string]int{"2026": 5}},
		{"2025-12-30T23:30:00Z", map[string]int{"2025": 1, "2026": 1}},
		{"2025-12-30T23:30:00Z", map[string]int{"2025": 1, "2026": 5, "2027": 1}},
		{"2025-12-30T23:30:00Z", map[string]int{"25": 1, "2026": 5}},
	} {
		wantError(t, ack(tc.at, tc.next, true), http.StatusBadRequest, "invalid")
	}
	wantError(t, ack("2025-12-30T23:30:00Z", map[string]int{"2025": 1, "2026": 5}, false), http.StatusBadRequest, "unconfirmed")
	wantError(t, e.do(e.signIn("sub-read", RightRead, RightSetup, RightManage), "POST", "/api/receipts/restore-ack",
		map[string]any{"restored_at": "2025-12-30T23:30:00Z"}), http.StatusForbidden, "forbidden")
	w = ack("2025-12-30T23:30:00Z", map[string]int{"2025": 1, "2026": 5}, true)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"restore_pending":false`) || !strings.Contains(w.Body.String(), `"next_numbers":{"2025":1,"2026":5}`) {
		t.Fatalf("ack %s", w.Body.String())
	}
	w = e.do(kasse, "POST", "/api/receipts", issueBody(second))
	mustStatus(t, w, http.StatusCreated)
	if w.Header().Get("X-Receipt-Number") != "2026-0005" {
		t.Fatalf("number %s", w.Header().Get("X-Receipt-Number"))
	}
	if e.query(`SELECT count(*) FROM number_floors`) != int64(2) || e.query(`SELECT count(*) FROM audit WHERE action = 'RESTORE_ACK'`) != int64(1) {
		t.Fatal("floors or audit")
	}
	wantError(t, ack("2025-12-30T23:30:00Z", map[string]int{"2025": 1, "2026": 9}, true), http.StatusConflict, "restore_not_pending")
	if e.query(`SELECT count(*) FROM number_floors`) != int64(2) {
		t.Fatal("floor without a restore")
	}
	if res, err := e.store.VerifyChain(context.Background(), 2026); err != nil || res.State != store.ChainComplete || len(res.Gaps) != 1 {
		t.Fatalf("chain %+v %v", res, err)
	}
}

// TestReceiptRights: every new route without a session 401, without its
// right 403, with it not refused (AK 5).
func TestReceiptRights(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	for _, tc := range []struct {
		method, target string
		right          string
		body           any
	}{
		{"GET", "/api/receipts", RightRead, nil},
		{"POST", "/api/receipts/preview", RightConfirm, map[string]any{"donation_id": "x"}},
		{"POST", "/api/receipts", RightConfirm, map[string]any{"donation_id": "x", "confirm": true, "liability_ack": true}},
		{"POST", "/api/receipts/restore-ack", RightConfirm, map[string]any{"restored_at": "x", "confirm": true}},
		{"POST", "/api/settings/backup-confirmed", RightSetup, map[string]any{"confirm": true}},
	} {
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
			t.Errorf("%s %s with %s: %d", tc.method, tc.target, tc.right, w.Code)
		}
		if tc.method == "POST" {
			wantError(t, e.doOrigin(e.signIn("sub-right", allRights...), "https://evil.example", tc.method, tc.target, tc.body), http.StatusForbidden, "forbidden")
		}
	}
}

// TestReceiptVos: the member's export holds the copy, the erasure keeps
// it (AK 11).
func TestReceiptVos(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse, id := e.readyForReceipts()
	mustStatus(t, e.do(kasse, "POST", "/api/receipts", issueBody(id)), http.StatusCreated)
	w := e.vosCall("GET", "/vos/export?subject="+memberA+"&subject_kind=member")
	mustStatus(t, w, http.StatusOK)
	doc := decodeBody[exportDoc[store.MemberExport]](t, w)
	if len(doc.Data.Receipts) != 1 || doc.Data.Receipts[0].HTML == nil || !strings.Contains(*doc.Data.Receipts[0].HTML, "Lindenallee 7") ||
		doc.Data.Receipts[0].Number != "2026-0001" {
		t.Fatalf("export %+v", doc.Data.Receipts)
	}
	w = e.vosCall("POST", "/vos/erase?subject="+memberA+"&subject_kind=member")
	if !strings.Contains(w.Body.String(), `"retained":["donations","donors","receipts"]`) || e.query(`SELECT count(*) FROM receipts`) != int64(1) {
		t.Fatalf("erase %s", w.Body.String())
	}
	acc := decodeBody[exportDoc[store.AccountExport]](t, e.vosCall("GET", "/vos/export?subject=sub-kasse"))
	if len(acc.Data.ReceiptsIssued) != 1 {
		t.Fatalf("account %+v", acc.Data)
	}
}
