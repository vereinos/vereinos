package api

import (
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestMayDecide: who confirms or declines which action (F4d-ii, table of
// the spec), only ever with finanzen.lesen, and the code of a refusal;
// an unknown action nobody. The cases are shared with
// web/finanzen/src/lib/rights.test.ts, so both keep the same table.
func TestMayDecide(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "may_decide.json"))
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Cases []struct {
			Action string   `json:"action"`
			Rights []string `json:"rights"`
			Want   bool     `json:"want"`
			Code   string   `json:"code"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Cases) == 0 {
		t.Fatal("no cases")
	}
	for _, tc := range table.Cases {
		sess := &session.Session{Rights: tc.Rights}
		if got := mayDecide(tc.Action, sess); got != tc.Want {
			t.Errorf("%s %v: %v, want %v", tc.Action, tc.Rights, got, tc.Want)
		}
		if got := refusal(tc.Action, sess); got != tc.Code {
			t.Errorf("%s %v: code %q, want %q", tc.Action, tc.Rights, got, tc.Code)
		}
		if tc.Want == (tc.Code != "") || (tc.Code == "read_required" && slices.Contains(tc.Rights, RightRead)) {
			t.Errorf("%s %v: inconsistent case", tc.Action, tc.Rights)
		}
	}
}

// TestFourEyesOffApproval: with four eyes on, switching off answers 202
// with FOUR_EYES_OFF and saves the other fields, a second request is 409;
// buchen alone neither sees nor decides it, einrichten alone not a
// reversal, a sub cash box none; the confirmation by another account
// with bestaetigen switches off (F4d-ii AK 2–4, 8).
func TestFourEyesOffApproval(t *testing.T) {
	b := newSubCash(t)
	w := b.do(b.kasse, "PUT", "/api/settings", map[string]any{"small_business": true, "four_eyes": false})
	mustStatus(t, w, http.StatusOK)
	if n := b.query(`SELECT count(*) FROM approvals`); n != int64(0) {
		t.Fatalf("%v approvals with four eyes off", n)
	}
	b.fourEyes(true)
	e := b.book(b.income(b.bank.ID, "2026-11-20", 100))[0]
	reverse := b.requestReverse(b.kasse, e.ID)

	w = b.do(b.kasse, "PUT", "/api/settings", map[string]any{"small_business": false, "four_eyes": false})
	mustStatus(t, w, http.StatusAccepted)
	got := decodeBody[settingsRequested](t, w)
	off := got.Approval
	if !got.Settings.FourEyes || got.Settings.SmallBusiness || off.Action != store.ActionFourEyesOff || off.ObjectID != "settings" ||
		off.State != store.ApprovalPending || !off.Mine {
		t.Fatalf("%s", w.Body.String())
	}
	wantError(t, b.do(b.kasse, "PUT", "/api/settings", map[string]any{"small_business": true, "four_eyes": false}), http.StatusConflict,
		"approval_pending")
	if s := b.query(`SELECT small_business FROM settings`); s != int64(0) {
		t.Fatalf("second request saved: %v", s)
	}

	buchen := b.signIn("sub-buchen", RightRead, RightBook)
	setup := b.signIn("sub-setup2", RightRead, RightSetup)
	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	visible := func(cookie *http.Cookie) map[string]bool {
		t.Helper()
		w := b.do(cookie, "GET", "/api/approvals", nil)
		mustStatus(t, w, http.StatusOK)
		out := map[string]bool{}
		for _, a := range decodeBody[approvalsView](t, w).Approvals {
			out[a.ID] = true
		}
		return out
	}
	for name, tc := range map[string]struct {
		cookie *http.Cookie
		want   map[string]bool
	}{
		"kasse":    {b.kasse, map[string]bool{reverse.ID: true, off.ID: true}},
		"buchen":   {buchen, map[string]bool{reverse.ID: true}},
		"setup":    {setup, map[string]bool{off.ID: true}},
		"vorstand": {vorstand, map[string]bool{reverse.ID: true, off.ID: true}},
		"teil":     {b.teil, map[string]bool{}},
	} {
		if got := visible(tc.cookie); !maps.Equal(got, tc.want) {
			t.Errorf("%s sees %v", name, got)
		}
	}
	wantError(t, b.do(buchen, "GET", "/api/approvals/"+off.ID, nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(b.teil, "GET", "/api/approvals/"+off.ID, nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(setup, "GET", "/api/approvals/"+reverse.ID, nil), http.StatusNotFound, "not_found")
	for _, tc := range []struct {
		cookie *http.Cookie
		id     string
		sum    string
		status int
		code   string
	}{
		{buchen, off.ID, off.PayloadSHA256, http.StatusForbidden, "forbidden"},
		{setup, reverse.ID, reverse.PayloadSHA256, http.StatusForbidden, "forbidden"},
		{b.teil, off.ID, off.PayloadSHA256, http.StatusForbidden, "forbidden"},
		{b.kasse, off.ID, off.PayloadSHA256, http.StatusForbidden, "same_person"},
		{vorstand, off.ID, strings.Repeat("0", 64), http.StatusConflict, "payload_mismatch"},
	} {
		wantError(t, b.do(tc.cookie, "POST", "/api/approvals/"+tc.id+"/confirm", confirmBody(tc.sum)), tc.status, tc.code)
	}
	wantError(t, b.do(buchen, "POST", "/api/approvals/"+off.ID+"/cancel", confirmed), http.StatusForbidden, "forbidden")
	wantError(t, b.do(setup, "POST", "/api/approvals/"+reverse.ID+"/cancel", confirmed), http.StatusForbidden, "forbidden")
	wantError(t, b.do(b.teil, "POST", "/api/approvals/"+off.ID+"/cancel", confirmed), http.StatusNotFound, "not_found")
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, off.ID); s != "PENDING" {
		t.Fatalf("state %v", s)
	}

	mustStatus(t, b.do(vorstand, "POST", "/api/approvals/"+off.ID+"/confirm", confirmBody(off.PayloadSHA256)), http.StatusOK)
	if s := b.query(`SELECT four_eyes FROM settings`); s != int64(0) {
		t.Fatalf("four_eyes %v", s)
	}
	for q, want := range map[string]int64{
		`SELECT count(*) FROM audit_log WHERE action = 'SETTINGS_CHANGED' AND detail = 'FOUR_EYES_OFF' AND sub = 'sub-kasse'`:                         1,
		`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND sub = 'sub-vorstand' AND object_id = '` + off.ID + `'`: 1,
		`SELECT count(*) FROM approvals WHERE id = '` + reverse.ID + `' AND state = 'PENDING'`:                                                        1,
	} {
		if n := b.query(q); n != want {
			t.Errorf("%s: %v", q, n)
		}
	}
	// einrichten alone may decide it as well.
	b.fourEyes(true)
	w = b.do(b.kasse, "PUT", "/api/settings", map[string]any{"small_business": true, "four_eyes": false})
	mustStatus(t, w, http.StatusAccepted)
	again := decodeBody[settingsRequested](t, w).Approval
	mustStatus(t, b.do(setup, "POST", "/api/approvals/"+again.ID+"/cancel", confirmed), http.StatusOK)
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, again.ID); s != "DECLINED" {
		t.Fatalf("state %v", s)
	}
}

// TestCloseYearApproval: with four eyes on, closing answers 202 with
// CLOSE_YEAR and leaves the year open; a request out of order fails at
// once; buchen or einrichten alone neither see nor decide it; a changed
// checklist keeps it open; abschliessen alone confirms and the closing
// runs as the requesting account. Neither payload nor its hash reach
// the log (F4d-ii AK 5–9).
func TestCloseYearApproval(t *testing.T) {
	b := newClosingBooks(t)
	b.fourEyes(true)
	c := b.checklist()
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(strings.Repeat("0", 64), 30_000)), http.StatusConflict,
		"checklist_changed")
	w := b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 1))
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"bank_mismatch"`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	w = b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_000))
	mustStatus(t, w, http.StatusAccepted)
	a := decodeBody[approvalView](t, w).Approval
	if a.Action != store.ActionCloseYear || a.ObjectID != "2025" || !strings.Contains(string(a.Payload), `"statement_cents":30000`) {
		t.Fatalf("%s", w.Body.String())
	}
	unchanged := func() {
		t.Helper()
		if n := b.query(`SELECT count(*) FROM year_closings`); n != int64(0) {
			t.Fatalf("closings %v", n)
		}
		if n := b.query(`SELECT count(*) FROM fiscal_years WHERE year = 2026`); n != int64(0) {
			t.Fatalf("2026 opened")
		}
		if s := b.query(`SELECT state FROM fiscal_years WHERE year = 2025`); s != "OPEN" {
			t.Fatalf("state %v", s)
		}
	}
	unchanged()
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_000)), http.StatusConflict, "approval_pending")

	buchen := b.signIn("sub-buchen", RightRead, RightBook)
	setup := b.signIn("sub-setup2", RightRead, RightSetup)
	closer := b.signIn("sub-close2", RightRead, RightClose)
	for _, cookie := range []*http.Cookie{buchen, setup} {
		wantError(t, b.do(cookie, "GET", "/api/approvals/"+a.ID, nil), http.StatusNotFound, "not_found")
		wantError(t, b.do(cookie, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "forbidden")
		wantError(t, b.do(cookie, "POST", "/api/approvals/"+a.ID+"/cancel", confirmed), http.StatusForbidden, "forbidden")
	}
	wantError(t, b.do(b.kasse, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "same_person")

	// A new entry changes the checklist: the confirmation fails, the
	// approval stays open; withdrawn and requested again it goes through.
	b.book(b.income(b.bank.ID, "2025-12-30", 100))
	wantError(t, b.do(closer, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusConflict, "checklist_changed")
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, a.ID); s != "PENDING" {
		t.Fatalf("state %v", s)
	}
	unchanged()
	mustStatus(t, b.do(b.kasse, "POST", "/api/approvals/"+a.ID+"/cancel", confirmed), http.StatusOK)
	c = b.checklist()
	w = b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_100))
	mustStatus(t, w, http.StatusAccepted)
	a = decodeBody[approvalView](t, w).Approval

	w = b.do(closer, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256))
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.Approval](t, w); got.State != store.ApprovalConfirmed {
		t.Fatalf("%s", w.Body.String())
	}
	for q, want := range map[string]any{
		`SELECT closed_by_sub FROM year_closings WHERE year = 2025`:                                                "sub-kasse",
		`SELECT state FROM fiscal_years WHERE year = 2025`:                                                         "CLOSED",
		`SELECT count(*) FROM audit_log WHERE action = 'YEAR_CLOSED' AND sub = 'sub-kasse'`:                        int64(1),
		`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND sub = 'sub-close2'`: int64(1),
	} {
		if got := b.query(q); got != want {
			t.Errorf("%s: %v, want %v", q, got, want)
		}
	}
	chain := decodeBody[store.ChainResult](t, b.do(b.kasse, "GET", "/api/years/2025/chain", nil))
	if chain.State != store.ChainComplete {
		t.Fatalf("%+v", chain)
	}
	if logs := b.logs.String(); strings.Contains(logs, a.PayloadSHA256) || strings.Contains(logs, c.ChecklistSHA256) ||
		strings.Contains(logs, "statement_cents") || strings.Contains(logs, "30100") {
		t.Fatalf("log: %s", logs)
	}
}

// TestNewActionsSubjects: /vos/export holds the new approvals with their
// payload, /vos/erase withdraws the open one and names approvals in
// retained for the confirmed one; /vos/records names the new contents
// (F4d-ii AK 9).
func TestNewActionsSubjects(t *testing.T) {
	b := newClosingBooks(t)
	b.fourEyes(true)
	w := b.do(b.kasse, "PUT", "/api/settings", map[string]any{"small_business": true, "four_eyes": false})
	mustStatus(t, w, http.StatusAccepted)
	off := decodeBody[settingsRequested](t, w).Approval
	w = b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(b.checklist().ChecklistSHA256, 30_000))
	mustStatus(t, w, http.StatusAccepted)
	closing := decodeBody[approvalView](t, w).Approval
	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	mustStatus(t, b.do(vorstand, "POST", "/api/approvals/"+closing.ID+"/confirm", confirmBody(closing.PayloadSHA256)), http.StatusOK)

	w = b.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	exp := decodeBody[struct {
		Data store.AccountExport `json:"data"`
	}](t, w)
	actions := map[string]bool{}
	for _, a := range exp.Data.Approvals {
		actions[a.Action] = true
	}
	if !actions[store.ActionFourEyesOff] || !actions[store.ActionCloseYear] || !strings.Contains(w.Body.String(), `"statement_cents":30000`) {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.vosCall("POST", "/vos/erase?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"approvals"`) {
		t.Fatalf("%s", w.Body.String())
	}
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, off.ID); s != "WITHDRAWN" {
		t.Fatalf("state %v", s)
	}
	if s := b.query(`SELECT four_eyes FROM settings`); s != int64(1) {
		t.Fatalf("four_eyes %v", s)
	}
	w = b.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	if body := w.Body.String(); !strings.Contains(body, "Kontoauszug") || !strings.Contains(body, "Übertragskorrektur") ||
		!strings.Contains(body, "1 Jahr nach der Anfrage") {
		t.Fatalf("%s", body)
	}
}
