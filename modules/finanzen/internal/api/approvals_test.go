package api

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// stornoReason is the reason of the reversals in these tests; it must
// never reach a log.
const stornoReason = "Spende von Hilde Muster doppelt"

// fourEyes switches four eyes as kasse; switching it off when it is on is
// a FOUR_EYES_OFF that sub-zweite with bestaetigen confirms.
func (b books) fourEyes(on bool) {
	b.t.Helper()
	w := b.do(b.kasse, "PUT", "/api/settings", map[string]any{"small_business": true, "four_eyes": on})
	if w.Code == http.StatusAccepted && !on {
		a := decodeBody[settingsRequested](b.t, w).Approval
		second := b.signIn("sub-zweite", RightRead, RightConfirm)
		mustStatus(b.t, b.do(second, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusOK)
		return
	}
	mustStatus(b.t, w, http.StatusOK)
}

// requestReverse asks for the reversal of id as cookie and returns the
// approval of the answer 202.
func (b books) requestReverse(cookie *http.Cookie, id string) store.Approval {
	b.t.Helper()
	w := b.do(cookie, "POST", "/api/entries/"+id+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": stornoReason})
	mustStatus(b.t, w, http.StatusAccepted)
	return decodeBody[approvalView](b.t, w).Approval
}

func confirmBody(sum string) map[string]any {
	return map[string]any{"confirm": true, "payload_sha256": sum}
}

// TestFourEyesOff: without four_eyes a reversal books at once as before
// and writes no approval; GET /api/settings shows four_eyes false (AK 1).
func TestFourEyesOff(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  *bool
	}{{"never set", nil}, {"switched off", ptrTo(false)}} {
		t.Run(tc.name, func(t *testing.T) {
			b := newBooks(t)
			if tc.set != nil {
				b.fourEyes(true)
				b.fourEyes(*tc.set)
			}
			w := b.do(b.kasse, "GET", "/api/settings", nil)
			mustStatus(t, w, http.StatusOK)
			if !strings.Contains(w.Body.String(), `"four_eyes":false`) {
				t.Fatalf("%s", w.Body.String())
			}
			e := b.book(b.income(b.bank.ID, "2026-11-20", 100))[0]
			w = b.reverse(e.ID, map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"})
			mustStatus(t, w, http.StatusCreated)
			if got := decodeBody[entriesView](t, w).Entries; len(got) != 1 || got[0].ReversesID == nil || *got[0].ReversesID != e.ID {
				t.Fatalf("%s", w.Body.String())
			}
			if n := b.query(`SELECT count(*) FROM approvals WHERE action = 'REVERSE'`); n != int64(0) {
				t.Fatalf("%v approvals", n)
			}
		})
	}
}

func ptrTo[T any](v T) *T { return &v }

// TestFourEyesSwitch: only finanzen.einrichten switches; PUT without the
// field keeps it; each change is in the audit log (AK 2).
func TestFourEyesSwitch(t *testing.T) {
	b := newBooks(t)
	noSetup := b.signIn("sub-buchen", RightRead, RightBook, RightConfirm, RightClose)
	wantError(t, b.do(noSetup, "PUT", "/api/settings", map[string]any{"small_business": true, "four_eyes": true}), http.StatusForbidden, "forbidden")
	b.fourEyes(true)
	mustStatus(t, b.do(b.kasse, "PUT", "/api/settings", map[string]any{"small_business": true}), http.StatusOK)
	w := b.do(noSetup, "GET", "/api/settings", nil)
	mustStatus(t, w, http.StatusOK)
	if !decodeBody[store.Settings](t, w).FourEyes {
		t.Fatalf("%s", w.Body.String())
	}
	b.fourEyes(false)
	for detail, want := range map[string]int64{"FOUR_EYES_ON": 1, "FOUR_EYES_OFF": 1} {
		if n := b.query(`SELECT count(*) FROM audit_log WHERE action = 'SETTINGS_CHANGED' AND detail = ? AND sub = 'sub-kasse'`, detail); n != want {
			t.Errorf("%s: %v", detail, n)
		}
	}
}

// TestFourEyesFlow: with four eyes on a reversal answers 202 and books
// nothing; refusals as without four eyes; a second request 409; the
// requesting account, also with bestaetigen by now, cannot confirm;
// another with bestaetigen only confirms the hash it saw and the reversal
// is booked as the requesting account (AK 3–7). The log holds neither
// payload nor reason (AK 11).
func TestFourEyesFlow(t *testing.T) {
	b := newBooks(t)
	e := b.book(b.income(b.bank.ID, "2026-11-20", 100))[0]
	reversed := b.book(b.income(b.bank.ID, "2026-11-20", 50))[0]
	mustStatus(t, b.reverse(reversed.ID, map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"}), http.StatusCreated)
	pair := b.book(b.transfer(b.bank.ID, b.cash.ID, "2026-11-20", 300))
	b.fourEyes(true)
	buchen := b.signIn("sub-buchen", RightRead, RightBook)
	for _, tc := range []struct {
		name   string
		id     string
		body   map[string]any
		status int
		code   string
	}{
		{"unknown entry", store.NewUUID(), map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"}, 404, "not_found"},
		{"reversed", reversed.ID, map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"}, 409, "already_reversed"},
		{"booked_on", e.ID, map[string]any{"booked_on": "2026-13-01", "reason": "Irrtum"}, 400, "invalid"},
		{"booked_on after today", e.ID, map[string]any{"booked_on": "2026-11-26", "reason": "Irrtum"}, 400, "invalid"},
		{"no reason", e.ID, map[string]any{"booked_on": "2026-11-25"}, 400, "invalid"},
	} {
		wantError(t, b.do(buchen, "POST", "/api/entries/"+tc.id+"/reverse", tc.body), tc.status, tc.code)
	}
	if n := b.query(`SELECT count(*) FROM approvals`); n != int64(0) {
		t.Fatalf("%v approvals", n)
	}
	entries := b.query(`SELECT count(*) FROM entries`)
	a := b.requestReverse(buchen, e.ID)
	sum := sha256.Sum256(a.Payload)
	if a.State != store.ApprovalPending || !a.Mine || a.ObjectID != e.ID || a.PayloadSHA256 != hex.EncodeToString(sum[:]) || a.ExpiresAt <= a.RequestedAt {
		t.Fatalf("%+v", a)
	}
	if n := b.query(`SELECT count(*) FROM entries`); n != entries {
		t.Fatalf("%v entries, were %v", n, entries)
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'REQUESTED' AND object_id = ?`, a.ID); n != int64(1) {
		t.Fatalf("%v REQUESTED", n)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/entries/"+e.ID+"/reverse", map[string]any{"booked_on": "2026-11-24", "reason": "Irrtum"}),
		http.StatusConflict, "approval_pending")
	b.requestReverse(buchen, pair[1].ID)
	wantError(t, b.do(b.kasse, "POST", "/api/entries/"+pair[0].ID+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"}),
		http.StatusConflict, "approval_pending")

	// The requesting account, now with bestaetigen as well: same_person.
	again := b.signIn("sub-buchen", RightRead, RightBook, RightConfirm)
	wantError(t, b.do(again, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "same_person")
	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", map[string]any{"confirm": true}), http.StatusConflict, "payload_mismatch")
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(strings.Repeat("0", 64))), http.StatusConflict, "payload_mismatch")
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", map[string]any{"payload_sha256": a.PayloadSHA256}), http.StatusBadRequest, "unconfirmed")
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+store.NewUUID()+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusNotFound, "not_found")
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, a.ID); s != "PENDING" {
		t.Fatalf("state %v", s)
	}
	w := b.do(vorstand, "GET", "/api/approvals?state=PENDING", nil)
	mustStatus(t, w, http.StatusOK)
	if list := decodeBody[approvalsView](t, w).Approvals; len(list) != 2 || list[0].Mine || strings.Contains(w.Body.String(), "sub-") {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256))
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.Approval](t, w); got.State != store.ApprovalConfirmed || got.Mine {
		t.Fatalf("%s", w.Body.String())
	}
	if n := b.query(`SELECT count(*) FROM entries WHERE reverses_id = ? AND created_by_sub = 'sub-buchen' AND text = ?`, e.ID, stornoReason); n != int64(1) {
		t.Fatalf("%v reversals", n)
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND sub = 'sub-vorstand'`); n != int64(1) {
		t.Fatalf("%v CONFIRMED", n)
	}
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusConflict, "approval_closed")
	w = b.do(b.kasse, "GET", "/api/years/2026/chain", nil)
	mustStatus(t, w, http.StatusOK)
	if c := decodeBody[store.ChainResult](t, w); c.State != store.ChainComplete {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.do(buchen, "GET", "/api/approvals/"+a.ID, nil)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.Approval](t, w); !got.Mine || got.State != store.ApprovalConfirmed {
		t.Fatalf("%s", w.Body.String())
	}
	wantError(t, b.do(buchen, "GET", "/api/approvals?state=OPEN", nil), http.StatusBadRequest, "invalid")
	if logs := b.logs.String(); strings.Contains(logs, "Hilde") || strings.Contains(logs, a.PayloadSHA256) {
		t.Fatalf("log: %s", logs)
	}
}

// TestFourEyesLater: expiry after 7 days; a restore between request and
// confirmation answers restore_unconfirmed and leaves the approval open;
// withdraw and decline (AK 8, 9).
func TestFourEyesLater(t *testing.T) {
	b, marker := restoreBooks(t)
	b.fourEyes(true)
	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	e := b.book(b.income(b.bank.ID, "2026-11-20", 100))[0]
	a := b.requestReverse(b.kasse, e.ID)
	if err := os.WriteFile(marker, []byte("2026-11-25T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusConflict, "restore_unconfirmed")
	wantError(t, b.do(b.kasse, "POST", "/api/entries/"+e.ID+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": "x"}),
		http.StatusConflict, "restore_unconfirmed")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, a.ID); s != "PENDING" {
		t.Fatalf("state %v", s)
	}
	b.setToday("2026-12-02")
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusConflict, "expired")
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, a.ID); s != "EXPIRED" {
		t.Fatalf("state %v", s)
	}
	for _, tc := range []struct {
		cookie *http.Cookie
		state  string
	}{{b.kasse, "WITHDRAWN"}, {vorstand, "DECLINED"}} {
		r := b.do(b.kasse, "POST", "/api/entries/"+e.ID+"/reverse", map[string]any{"booked_on": "2026-12-02", "reason": "Irrtum"})
		mustStatus(t, r, http.StatusAccepted)
		id := decodeBody[approvalView](t, r).Approval.ID
		wantError(t, b.do(tc.cookie, "POST", "/api/approvals/"+id+"/cancel", map[string]any{}), http.StatusBadRequest, "unconfirmed")
		w := b.do(tc.cookie, "POST", "/api/approvals/"+id+"/cancel", confirmed)
		mustStatus(t, w, http.StatusOK)
		if got := decodeBody[store.Approval](t, w); got.State != tc.state {
			t.Fatalf("%s", w.Body.String())
		}
	}
	if n := b.query(`SELECT count(*) FROM entries WHERE reverses_id IS NOT NULL`); n != int64(0) {
		t.Fatalf("%v reversals", n)
	}
}

// TestFourEyesRights: lesen only gets 403 on confirm and cancel; a sub
// cash box alone 403 on confirm, 404 on a foreign approval, sees only
// those on its own accounts and withdraws only its own (AK 10).
func TestFourEyesRights(t *testing.T) {
	b := newSubCash(t)
	b.fourEyes(true)
	own := b.book(b.income(b.k3.ID, "2026-11-20", 100))[0]
	foreign := b.book(b.income(b.bank.ID, "2026-11-20", 100))[0]
	other := b.book(b.income(b.cash.ID, "2026-11-20", 100))[0]
	mine := b.requestReverse(b.teil, own.ID)
	wantError(t, b.do(b.teil, "POST", "/api/entries/"+foreign.ID+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"}),
		http.StatusNotFound, "not_found")
	notMine := b.requestReverse(b.kasse, other.ID)
	onBank := b.requestReverse(b.kasse, foreign.ID)

	reader := b.signIn("sub-leser", RightRead)
	for _, target := range []string{"/api/approvals/" + mine.ID + "/confirm", "/api/approvals/" + mine.ID + "/cancel"} {
		wantError(t, b.do(reader, "POST", target, confirmBody(mine.PayloadSHA256)), http.StatusForbidden, "forbidden")
	}
	wantError(t, b.do(reader, "GET", "/api/approvals", nil), http.StatusForbidden, "forbidden")
	wantError(t, b.do(b.teil, "POST", "/api/approvals/"+notMine.ID+"/confirm", confirmBody(notMine.PayloadSHA256)), http.StatusForbidden, "forbidden")
	wantError(t, b.do(b.teil, "GET", "/api/approvals/"+onBank.ID, nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(b.teil, "POST", "/api/approvals/"+onBank.ID+"/cancel", confirmed), http.StatusNotFound, "not_found")
	wantError(t, b.do(b.teil, "POST", "/api/approvals/"+notMine.ID+"/cancel", confirmed), http.StatusForbidden, "forbidden")
	w := b.do(b.teil, "GET", "/api/approvals", nil)
	mustStatus(t, w, http.StatusOK)
	list := decodeBody[approvalsView](t, w).Approvals
	ids := map[string]bool{}
	for _, a := range list {
		ids[a.ID] = a.Mine
	}
	if len(list) != 2 || !ids[mine.ID] || ids[notMine.ID] || strings.Contains(w.Body.String(), onBank.ID) {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.do(b.teil, "POST", "/api/approvals/"+mine.ID+"/cancel", confirmed)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.Approval](t, w); got.State != store.ApprovalWithdrawn {
		t.Fatalf("%s", w.Body.String())
	}
	// Another account with buchen only declines and confirms.
	buchen := b.signIn("sub-buchen", RightRead, RightBook)
	mustStatus(t, b.do(buchen, "POST", "/api/approvals/"+onBank.ID+"/cancel", confirmed), http.StatusOK)
	mustStatus(t, b.do(buchen, "POST", "/api/approvals/"+notMine.ID+"/confirm", confirmBody(notMine.PayloadSHA256)), http.StatusOK)
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, onBank.ID); s != "DECLINED" {
		t.Fatalf("state %v", s)
	}
}

// TestFourEyesSubjects: /vos/export shows the approvals of an account
// with payload, /vos/erase withdraws its open ones and names approvals in
// retained for a confirmed one; /vos/records lists approvals (AK 11).
func TestFourEyesSubjects(t *testing.T) {
	b := newBooks(t)
	b.fourEyes(true)
	e1 := b.book(b.income(b.bank.ID, "2026-11-20", 100))[0]
	e2 := b.book(b.income(b.bank.ID, "2026-11-20", 200))[0]
	done := b.requestReverse(b.kasse, e1.ID)
	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	mustStatus(t, b.do(vorstand, "POST", "/api/approvals/"+done.ID+"/confirm", confirmBody(done.PayloadSHA256)), http.StatusOK)
	open := b.requestReverse(b.kasse, e2.ID)

	w := b.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	exp := decodeBody[struct {
		Data store.AccountExport `json:"data"`
	}](t, w)
	if len(exp.Data.Approvals) != 2 || !strings.Contains(w.Body.String(), "Hilde Muster") {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.vosCall("POST", "/vos/erase?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"approvals"`) {
		t.Fatalf("%s", w.Body.String())
	}
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, open.ID); s != "WITHDRAWN" {
		t.Fatalf("state %v", s)
	}
	w = b.vosCall("POST", "/vos/erase?subject=sub-nobody")
	mustStatus(t, w, http.StatusOK)
	if strings.Contains(w.Body.String(), `"approvals"`) {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"id":"approvals"`) || !strings.Contains(w.Body.String(), "1 Jahr nach der Anfrage") ||
		strings.Contains(w.Body.String(), "Freigaben nach dem Vier-Augen-Prinzip (noch nicht erhoben") {
		t.Fatalf("%s", w.Body.String())
	}
	if logs := b.logs.String(); strings.Contains(logs, "Hilde") {
		t.Fatalf("log: %s", logs)
	}
}

// TestMeFourEyes: GET /api/me tells four_eyes as GET /api/settings has it,
// also to a sub cash box alone, which may not read the settings.
func TestMeFourEyes(t *testing.T) {
	b := newSubCash(t)
	fourEyesOf := func(cookie *http.Cookie) any {
		t.Helper()
		w := b.do(cookie, "GET", "/api/me", nil)
		mustStatus(t, w, http.StatusOK)
		return decodeBody[map[string]any](t, w)["four_eyes"]
	}
	wantError(t, b.do(b.teil, "GET", "/api/settings", nil), http.StatusForbidden, "forbidden")
	for i, on := range []bool{false, true, false} {
		if i > 0 {
			b.fourEyes(on)
		}
		for name, cookie := range map[string]*http.Cookie{"kasse": b.kasse, "teil": b.teil} {
			if got := fourEyesOf(cookie); got != on {
				t.Fatalf("%s: four_eyes %v, want %v", name, got, on)
			}
		}
	}
}
