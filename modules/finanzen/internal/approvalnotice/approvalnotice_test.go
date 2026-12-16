package approvalnotice

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/notify"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestMessage: the text per action, the last day in Europe/Berlin, the
// link only with a module address.
func TestMessage(t *testing.T) {
	// 23:30 UTC on December 1st is December 2nd in Berlin.
	const expires = "2026-12-01T23:30:00.000000Z"
	for _, tc := range []struct {
		action, object, box string
		de, en              string
	}{
		{store.ActionReverse, "e-1", "", "Ein Storno wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"A reversal is waiting for confirmation by a second person. Open until 2026-12-02."},
		{store.ActionFourEyesOff, "settings", "", "Das Ausschalten des Vier-Augen-Prinzips wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"Switching off four eyes is waiting for confirmation by a second person. Open until 2026-12-02."},
		{store.ActionCloseYear, "2025", "", "Der Jahresabschluss 2025 wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"The closing of 2025 is waiting for confirmation by a second person. Open until 2026-12-02."},
		{store.ActionCloseYear, "20x5", "", "Eine Freigabe wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"An approval is waiting for confirmation by a second person. Open until 2026-12-02."},
		{store.ActionOpenCashBox, "F2", "F2", "Das Öffnen der Festkasse F2 wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"Opening the cash box F2 is waiting for confirmation by a second person. Open until 2026-12-02."},
		{store.ActionCloseCashBox, "0d6c3a52-0000-4000-8000-000000000000", "F2", "Das Schließen der Kasse F2 wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"Closing the cash box F2 is waiting for confirmation by a second person. Open until 2026-12-02."},
		{store.ActionCloseCashBox, "0d6c3a52-0000-4000-8000-000000000000", "", "Eine Freigabe wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"An approval is waiting for confirmation by a second person. Open until 2026-12-02."},
		{store.ActionOpenCashBox, "f2", "f2 <b>", "Eine Freigabe wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"An approval is waiting for confirmation by a second person. Open until 2026-12-02."},
		{store.ActionAccountChange, "K2", "", "Eine Änderung am Konto K2 wartet auf die Bestätigung durch eine zweite Person, die Bestätigen oder Einrichten darf. Offen bis 02.12.2026.",
			"A change of the account K2 is waiting for confirmation by a second person who may confirm or set up. Open until 2026-12-02."},
		{store.ActionAccountChange, "k2 <b>", "", "Eine Freigabe wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"An approval is waiting for confirmation by a second person. Open until 2026-12-02."},
		{store.ActionCountDifference, "0d6c3a52-0000-4000-8000-000000000000", "K1",
			"Zählung der Kasse K1 mit Differenz: Bitte prüfen und bestätigen (wer Buchen oder Bestätigen darf). Offen bis 02.12.2026.",
			"Count of the cash box K1 with a difference: please check and confirm (anyone who may book or confirm). Open until 2026-12-02."},
		{store.ActionCountDifference, "0d6c3a52-0000-4000-8000-000000000000", "", "Eine Freigabe wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"An approval is waiting for confirmation by a second person. Open until 2026-12-02."},
		{store.ActionSettingChange, "notify_role", "",
			"Eine Änderung der Einstellungen (Funktion für Benachrichtigungen) wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"A change of the settings (role for notifications) is waiting for confirmation by a second person. Open until 2026-12-02."},
		{store.ActionSettingChange, "small_business", "", "Eine Freigabe wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"An approval is waiting for confirmation by a second person. Open until 2026-12-02."},
		{"OTHER", "x", "", "Eine Freigabe wartet auf die Bestätigung durch eine zweite Person. Offen bis 02.12.2026.",
			"An approval is waiting for confirmation by a second person. Open until 2026-12-02."},
	} {
		n := Message(store.Approval{ID: "a-1", Action: tc.action, ObjectID: tc.object, CashBox: tc.box, ExpiresAt: expires}, "vorstand", "https://m.example")
		if n.Text["de"] != tc.de || n.Text["en"] != tc.en || n.Key != "finanzen-approval-a-1" || n.Kind != Kind || n.Role != "vorstand" ||
			n.URL != "https://m.example/approvals" || n.Importance != "normal" {
			t.Errorf("%s: %+v", tc.action, n)
		}
	}
	if n := Message(store.Approval{ID: "a-1", Action: store.ActionReverse, ExpiresAt: "?"}, "vorstand", ""); n.URL != "" ||
		n.Text["de"] != "Ein Storno wartet auf die Bestätigung durch eine zweite Person." {
		t.Errorf("%+v", n)
	}
}

type fakeSender struct {
	status int
	err    error
	calls  int
}

func (f *fakeSender) Send(context.Context, notify.Notification) (int, error) {
	f.calls++
	return f.status, f.err
}

// TestReaches: true until the core refuses (400, 401, 403), unchanged
// without an answer, true again after any other answer; never without
// sender.
func TestReaches(t *testing.T) {
	f := &fakeSender{status: http.StatusAccepted}
	n := New(f, "")
	for _, step := range []struct {
		status int
		err    error
		want   bool
	}{
		{http.StatusAccepted, nil, true},
		{http.StatusBadRequest, nil, false},
		{0, errors.New("down"), false},
		{http.StatusInternalServerError, nil, true},
		{http.StatusUnauthorized, nil, false},
		{http.StatusAccepted, nil, true},
		{http.StatusForbidden, nil, false},
	} {
		f.status, f.err = step.status, step.err
		if _, err := n.Send(context.Background(), store.Approval{ID: "a"}, "vorstand"); (err != nil) != (step.err != nil) {
			t.Fatal(err)
		}
		if n.Reaches() != step.want {
			t.Fatalf("after %d/%v: %v", step.status, step.err, n.Reaches())
		}
	}
	var none *Notice
	if none.Reaches() || none.Sends() || New(nil, "").Reaches() {
		t.Fatal("reaches without sender")
	}
	if status, err := New(nil, "").Send(context.Background(), store.Approval{}, "vorstand"); status != 0 || err != nil {
		t.Fatal(status, err)
	}
}
