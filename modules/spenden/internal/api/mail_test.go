package api

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/spenden/internal/store"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// TestSettingsMemberMail: off from the start; a PUT with member_mail
// switches it and writes SETTINGS_CHANGED, one without keeps it, a
// non-bool is invalid (S5-ii AK 9). Only spenden.einrichten may: TestRights.
func TestSettingsMemberMail(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	if got := decodeBody[settingsBody](t, e.do(setup, "GET", "/api/settings", nil)); got.MemberMail {
		t.Fatal("on from the start")
	}
	body := maps.Clone(validSettings())
	body["member_mail"] = true
	if got := decodeBody[settingsBody](t, e.do(setup, "PUT", "/api/settings", body)); !got.MemberMail {
		t.Fatal("not switched on")
	}
	if got := decodeBody[settingsBody](t, e.do(setup, "PUT", "/api/settings", validSettings())); !got.MemberMail {
		t.Fatal("a PUT without member_mail switched it off")
	}
	body["member_mail"] = false
	if got := decodeBody[settingsBody](t, e.do(setup, "PUT", "/api/settings", body)); got.MemberMail {
		t.Fatal("not switched off")
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'SETTINGS_CHANGED' AND sub = 'sub-setup'`); n != int64(3) {
		t.Fatalf("audit %v", n)
	}
	body["member_mail"] = "ja"
	wantError(t, e.do(setup, "PUT", "/api/settings", body), http.StatusBadRequest, "invalid")
	reader := e.signIn("sub-reader", RightRead, RightManage, RightConfirm)
	body["member_mail"] = true
	wantError(t, e.do(reader, "PUT", "/api/settings", body), http.StatusForbidden, "forbidden")
	if got := decodeBody[settingsBody](t, e.do(setup, "GET", "/api/settings", nil)); got.MemberMail {
		t.Fatal("switched without the right")
	}
}

// TestRunQueuesMails: the run queues a mail for every member it issues
// to while member_mail is on, none for an external donor; the export of
// the member names mail_state, an erasure deletes the row, and
// /vos/records names the purpose (S5-ii AK 2, AK 10).
func TestRunQueuesMails(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	kasse := e.readyClub()
	body := receiptSettings()
	body["member_mail"] = true
	mustStatus(t, e.do(kasse, "PUT", "/api/settings", body), http.StatusOK)
	a := e.donor(kasse, map[string]any{"member": memberA}).ID
	b := e.donor(kasse, map[string]any{"member": memberB}).ID
	ext := e.donor(kasse, external("Erika Extern", "Weg 1", "09111", "Chemnitz")).ID
	e.give(kasse, a, true, "2026-03-01", 1000, "TRANSFER")
	e.give(kasse, b, true, "2026-03-01", 1000, "TRANSFER")
	e.give(kasse, b, true, "2026-04-01", 2000, "TRANSFER")
	e.give(kasse, ext, false, "2026-06-01", 700, "CASH")
	w := e.do(kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true, "liability_ack": true,
		"manual": map[string]any{a: manualAddress, b: manualAddress, ext: manualAddress}})
	mustStatus(t, w, http.StatusOK)
	if n := e.query(`SELECT count(*) FROM receipts`); n != int64(3) {
		t.Fatalf("receipts %v: %s", n, w.Body.String())
	}
	if n := e.query(`SELECT count(*) FROM receipt_mails m JOIN receipts r ON r.id = m.receipt_id WHERE m.state = 'PENDING' AND r.donor_id IN (?, ?)`, a, b); n != int64(2) {
		t.Fatalf("pending %v", n)
	}
	if n := e.query(`SELECT count(*) FROM receipt_mails`); n != int64(2) {
		t.Fatalf("rows %v", n)
	}
	if got := decodeBody[store.MailCounts](t, e.do(kasse, "GET", "/api/settings/mail", nil)); got != (store.MailCounts{Pending: 2}) {
		t.Fatalf("counts %+v", got)
	}

	w = e.vosCall("GET", "/vos/export?subject="+memberA+"&subject_kind=member")
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.Export, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	var exp struct {
		Data store.MemberExport `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &exp); err != nil {
		t.Fatal(err)
	}
	if len(exp.Data.Receipts) != 1 || exp.Data.Receipts[0].MailState == nil || *exp.Data.Receipts[0].MailState != store.MailPending {
		t.Fatalf("export %s", w.Body.String())
	}
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+memberA+"&subject_kind=member"), http.StatusOK)
	if n := e.query(`SELECT count(*) FROM receipt_mails m JOIN receipts r ON r.id = m.receipt_id WHERE r.donor_id = ?`, a); n != int64(0) {
		t.Fatalf("rows after erase %v", n)
	}
	if n := e.query(`SELECT count(*) FROM receipt_mails`); n != int64(1) {
		t.Fatalf("other member's row %v", n)
	}

	w = e.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"storage":"receipt_mails"`) || !strings.Contains(w.Body.String(), "Hinweis an das Mitglied, dass eine Bestätigung bereitliegt") {
		t.Fatalf("records %s", w.Body.String())
	}
}
