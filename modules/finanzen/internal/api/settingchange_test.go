package api

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/approvalnotice"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// putRole puts the settings with notify_role role (nil for null) and the
// other fields of body as cookie.
func (b books) putRole(cookie *http.Cookie, role any, body map[string]any) *httptest.ResponseRecorder {
	b.t.Helper()
	out := map[string]any{"small_business": true, "notify_role": role}
	maps.Copy(out, body)
	return b.do(cookie, "PUT", "/api/settings", out)
}

// storedRole is settings.notify_role as stored, "NULL" for the default.
func (b books) storedRole() any {
	b.t.Helper()
	return b.query(`SELECT coalesce(notify_role, 'NULL') FROM settings`)
}

// TestNotifyRoleRoutes: every way to change notify_role, PUT
// /api/settings (the settings page and the setup wizard send the same
// body), with four eyes off and on, by the switch before the call
// (F4d-ix AK 2).
func TestNotifyRoleRoutes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		on       bool
		from     any
		to       any
		body     map[string]any
		want     int
		wantRole any
		small    int64
	}{
		{"off: set", false, nil, "kassenwart", nil, http.StatusOK, "kassenwart", 1},
		{"off: change", false, "kassenwart", "vorstand", nil, http.StatusOK, "vorstand", 1},
		{"off: clear", false, "kassenwart", nil, nil, http.StatusOK, "NULL", 1},
		{"switched on in the same call", false, nil, "kassenwart", map[string]any{"four_eyes": true}, http.StatusOK, "kassenwart", 1},
		{"on: set", true, nil, "kassenwart", map[string]any{"small_business": false}, http.StatusAccepted, "NULL", 0},
		{"on: change", true, "kassenwart", "jugend", nil, http.StatusAccepted, "kassenwart", 1},
		{"on: clear", true, "kassenwart", nil, map[string]any{"small_business": false}, http.StatusAccepted, "kassenwart", 0},
		{"on: null to vorstand", true, nil, "vorstand", nil, http.StatusOK, "vorstand", 1},
		{"on: vorstand to null", true, "vorstand", nil, nil, http.StatusOK, "NULL", 1},
		{"on: same role", true, "kassenwart", "kassenwart", map[string]any{"small_business": false}, http.StatusOK, "kassenwart", 0},
		{"on: four_eyes true kept", true, nil, "kassenwart", map[string]any{"four_eyes": true}, http.StatusAccepted, "NULL", 1},
		{"on: with four_eyes false", true, nil, "kassenwart", map[string]any{"four_eyes": false}, http.StatusBadRequest, "NULL", 1},
		{"on: unknown role", true, nil, "kasse", nil, http.StatusUnprocessableEntity, "NULL", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newBooks(t)
			b.core.SetRoles("kassenwart", "vorstand", "jugend")
			// fourEyes sends no role, so the role goes in after it.
			b.fourEyes(tc.on)
			b.exec(`UPDATE settings SET notify_role = ?`, tc.from)
			audit := b.query(`SELECT count(*) FROM audit_log`)
			w := b.putRole(b.kasse, tc.to, tc.body)
			mustStatus(t, w, tc.want)
			if r := b.storedRole(); r != tc.wantRole {
				t.Fatalf("role %v, want %v", r, tc.wantRole)
			}
			if sb := b.query(`SELECT small_business FROM settings`); sb != tc.small && tc.want < 400 {
				t.Fatalf("small_business %v", sb)
			}
			approvals := b.query(`SELECT count(*) FROM approvals WHERE action = 'SETTING_CHANGE'`)
			switch tc.want {
			case http.StatusAccepted:
				v := decodeBody[settingsRequested](t, w)
				if v.Approval.Action != store.ActionSettingChange || v.Approval.ObjectID != "notify_role" || !v.Approval.Mine || !v.Notified ||
					v.Settings.NotifyRole != map[any]string{"NULL": "vorstand", "kassenwart": "kassenwart"}[tc.wantRole] {
					t.Fatalf("%s", w.Body.String())
				}
				if approvals != int64(1) {
					t.Fatalf("%v approvals", approvals)
				}
				wantError(t, b.putRole(b.kasse, "jugend", map[string]any{"small_business": true}), http.StatusConflict, "approval_pending")
			case http.StatusBadRequest, http.StatusUnprocessableEntity:
				if approvals != int64(0) || b.query(`SELECT count(*) FROM audit_log`) != audit {
					t.Fatal("changed")
				}
			default:
				if approvals != int64(0) {
					t.Fatalf("%v approvals", approvals)
				}
			}
		})
	}
}

// TestApprovalVisibleSettingChange: who sees a change of notify_role he
// did not request: bestaetigen or einrichten; never a sub cash box, it
// has no account (F4d-ix AK 4).
func TestApprovalVisibleSettingChange(t *testing.T) {
	own := scope{accounts: map[string]bool{"k": true}}
	a := store.Approval{Action: store.ActionSettingChange, ObjectID: "notify_role"}
	for _, tc := range []struct {
		name   string
		rights []string
		sc     scope
		want   bool
	}{
		{"bestaetigen", []string{RightRead, RightConfirm}, everyAccount, true},
		{"einrichten", []string{RightRead, RightSetup}, everyAccount, true},
		{"buchen", []string{RightRead, RightBook}, everyAccount, false},
		{"abschliessen", []string{RightRead, RightClose}, everyAccount, false},
		{"pruefen", []string{RightRead, RightAudit}, everyAccount, false},
		{"teilkasse", []string{RightSubCash}, own, false},
		{"teilkasse with einrichten", []string{RightSubCash, RightSetup}, own, false},
	} {
		if got := approvalVisible(&session.Session{Sub: "sub-x", Rights: tc.rights}, tc.sc, a); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestSettingChangeApproval: one notification to the role as it was,
// without the new role; who may decide sees and decides; the confirmation
// asks the core again (unknown_role and core_unavailable keep it open),
// setting_changed keeps it open; bestaetigen or einrichten confirm as the
// requesting account; the log has no payload (F4d-ix AK 3, 4).
func TestSettingChangeApproval(t *testing.T) {
	b := newSubCash(t)
	b.core.SetRoles("kassenwart", "vorstand", "jugendwart")
	b.fourEyes(true)
	b.exec(`UPDATE settings SET notify_role = 'kassenwart'`)
	request := func(role any) store.Approval {
		t.Helper()
		w := b.putRole(b.kasse, role, nil)
		mustStatus(t, w, http.StatusAccepted)
		return decodeBody[settingsRequested](t, w).Approval
	}
	notes := func() []approvalNote {
		var out []approvalNote
		for _, n := range b.core.Notifications() {
			if n.Kind == approvalnotice.Kind {
				out = append(out, approvalNote{role: n.To.Role, subject: n.To.Subject, de: n.Text["de"], en: n.Text["en"]})
			}
		}
		return out
	}
	a := request("jugendwart")
	got := notes()
	if len(got) != 1 || got[0].role != "kassenwart" || got[0].subject != "" ||
		got[0].de != "Eine Änderung der Einstellungen (Funktion für Benachrichtigungen) wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026." ||
		!strings.HasPrefix(got[0].en, "A change of the settings (role for notifications) is waiting") {
		t.Fatalf("notifications %+v", got)
	}
	for _, n := range got {
		if strings.Contains(n.de+n.en, "jugendwart") || strings.Contains(n.de+n.en, "kassenwart") {
			t.Fatalf("role named: %+v", n)
		}
	}

	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	setup := b.signIn("sub-setup2", RightRead, RightSetup)
	buchen := b.signIn("sub-buchen", RightRead, RightBook)
	closer := b.signIn("sub-close2", RightRead, RightClose)
	for name, tc := range map[string]struct {
		cookie *http.Cookie
		want   bool
	}{
		"kasse": {b.kasse, true}, "vorstand": {vorstand, true}, "setup": {setup, true},
		"buchen": {buchen, false}, "closer": {closer, false}, "teil": {b.teil, false}, "norole": {b.norole, false},
	} {
		w := b.do(tc.cookie, "GET", "/api/approvals", nil)
		seen := false
		if w.Code == http.StatusOK {
			for _, x := range decodeBody[approvalsView](t, w).Approvals {
				seen = seen || x.ID == a.ID
			}
		}
		if seen != tc.want {
			t.Errorf("%s sees %v", name, seen)
		}
	}
	for _, cookie := range []*http.Cookie{buchen, closer} {
		wantError(t, b.do(cookie, "GET", "/api/approvals/"+a.ID, nil), http.StatusNotFound, "not_found")
		wantError(t, b.do(cookie, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "forbidden")
		wantError(t, b.do(cookie, "POST", "/api/approvals/"+a.ID+"/cancel", confirmed), http.StatusForbidden, "forbidden")
	}
	wantError(t, b.do(b.teil, "GET", "/api/approvals/"+a.ID, nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(b.teil, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "forbidden")
	wantError(t, b.do(b.kasse, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "same_person")
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(strings.Repeat("0", 64))), http.StatusConflict, "payload_mismatch")

	// The core asked again: a role it no longer knows, or no answer,
	// leaves the approval open.
	pending := func() {
		t.Helper()
		if s := b.query(`SELECT state FROM approvals WHERE id = ?`, a.ID); s != "PENDING" || b.storedRole() != "kassenwart" {
			t.Fatalf("state %v, role %v", s, b.storedRole())
		}
	}
	b.core.SetRoles("kassenwart", "vorstand")
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusUnprocessableEntity, "unknown_role")
	pending()
	b.core.SetRoles("kassenwart", "vorstand", "jugendwart")
	b.core.SetRolesStatus(http.StatusInternalServerError)
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusServiceUnavailable, "core_unavailable")
	pending()
	b.core.SetRolesStatus(0)

	// Set otherwise meanwhile (four eyes off and on again): 409, open.
	b.withoutFourEyes(func() { mustStatus(t, b.putRole(b.kasse, "vorstand", nil), http.StatusOK) })
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusConflict, "setting_changed")
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, a.ID); s != "PENDING" || b.storedRole() != "vorstand" {
		t.Fatalf("state %v, role %v", s, b.storedRole())
	}
	mustStatus(t, b.do(b.kasse, "POST", "/api/approvals/"+a.ID+"/cancel", confirmed), http.StatusOK)

	for i, cookie := range []*http.Cookie{vorstand, setup} {
		role := []string{"jugendwart", "kassenwart"}[i]
		r := request(role)
		mustStatus(t, b.do(cookie, "POST", "/api/approvals/"+r.ID+"/confirm", confirmBody(r.PayloadSHA256)), http.StatusOK)
		if got := b.storedRole(); got != role {
			t.Fatalf("role %v, want %s", got, role)
		}
	}
	// Back to the default: no new check at the core.
	back := request(nil)
	b.core.SetRolesStatus(http.StatusInternalServerError)
	mustStatus(t, b.do(vorstand, "POST", "/api/approvals/"+back.ID+"/confirm", confirmBody(back.PayloadSHA256)), http.StatusOK)
	b.core.SetRolesStatus(0)
	for q, want := range map[string]any{
		`SELECT coalesce(notify_role, 'NULL') FROM settings`:                                                                "NULL",
		`SELECT count(*) FROM audit_log WHERE action = 'SETTINGS_CHANGED' AND detail = 'NOTIFY_ROLE' AND sub = 'sub-kasse'`: int64(3),
		`SELECT count(*) FROM audit_log WHERE detail = 'NOTIFY_ROLE'`:                                                       int64(3),
		`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND sub = 'sub-setup2'`:          int64(1),
	} {
		if got := b.query(q); got != want {
			t.Errorf("%s: %v, want %v", q, got, want)
		}
	}
	if logs := b.logs.String(); strings.Contains(logs, a.PayloadSHA256) || strings.Contains(logs, "jugendwart") || strings.Contains(logs, `"before"`) {
		t.Fatalf("log: %s", logs)
	}
}

type approvalNote struct{ role, subject, de, en string }

// withoutFourEyes runs fn with four_eyes 0 in the database and sets it
// back to 1.
func (b books) withoutFourEyes(fn func()) {
	b.t.Helper()
	b.exec(`UPDATE settings SET four_eyes = 0`)
	fn()
	b.exec(`UPDATE settings SET four_eyes = 1`)
}

// TestSettingChangeSubjects: /vos/export holds the approval with both
// roles, /vos/erase withdraws the open one; /vos/records names the
// contents and who may decide (F4d-ix AK 4).
func TestSettingChangeSubjects(t *testing.T) {
	b := newBooks(t)
	b.fourEyes(true)
	mustStatus(t, b.putRole(b.kasse, "kassenwart", nil), http.StatusAccepted)
	w := b.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if body := w.Body.String(); !strings.Contains(body, `"SETTING_CHANGE"`) || !strings.Contains(body, `kassenwart`) {
		t.Fatalf("%s", body)
	}
	mustStatus(t, b.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	if n := b.query(`SELECT count(*) FROM approvals WHERE action = 'SETTING_CHANGE' AND state = 'WITHDRAWN' AND requested_by_sub IS NULL`); n != int64(1) {
		t.Fatalf("%v withdrawn", n)
	}
	w = b.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	for _, want := range []string{"Änderung der Funktion für Benachrichtigungen", "Kennung der Funktion vorher und nachher",
		"Funktion für Benachrichtigungen finanzen.bestaetigen oder finanzen.einrichten"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("records without %q", want)
		}
	}
}
