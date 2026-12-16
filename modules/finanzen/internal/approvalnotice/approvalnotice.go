// Package approvalnotice tells settings.notify_role that an approval
// waits for a second person (F4d-v): one notification finanzen.approval
// per approval, sent after the request was committed and again by every
// daily run while it is PENDING. The key is the same each time, so the
// core stores it once: it forgets nothing it took under a key for 7 days
// (KeyTTL in core/internal/notify), and an approval expires after 7 days.
//
// The text says only that, and until when, something waits; for a
// closing also the year, for opening or closing a cash box, a change
// of an account or a count with a difference the code of the account;
// for a change of notify_role only that the role for notifications is
// meant, not which. No name, role, subject, amount, reason or document
// number. Nothing here logs.
package approvalnotice

import (
	"context"
	"net/http"
	"regexp"
	"sync/atomic"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/notify"
	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// Kind is the kind of notification of provides.notifications.
const Kind = "finanzen.approval"

// Sender sends a notification and returns the status of the core
// (*notify.Sender).
type Sender interface {
	Send(ctx context.Context, n notify.Notification) (int, error)
}

// Notice sends the notifications of approvals and remembers, in memory
// only, whether the core refused the last one. A nil *Notice sends
// nothing.
type Notice struct {
	sender    Sender
	moduleURL string
	refused   atomic.Bool
}

// New returns a Notice. sender nil sends nothing (sign-in not
// configured); moduleURL "" sends no link.
func New(sender Sender, moduleURL string) *Notice {
	return &Notice{sender: sender, moduleURL: moduleURL}
}

// Sends reports whether there is a sender.
func (n *Notice) Sends() bool { return n != nil && n.sender != nil }

// Reaches reports whether a notification can reach the role: there is a
// sender, and the last answer of the core to finanzen.approval was no
// refusal (400, 401, 403). Until the first answer it is true.
func (n *Notice) Reaches() bool {
	return n.Sends() && !n.refused.Load()
}

// Send sends the notification of a to role and reports whether the core
// took it (202). An answer of the core updates Reaches; a call without
// answer leaves it as it was. Without sender it sends nothing and
// returns status 0 and no error.
func (n *Notice) Send(ctx context.Context, a store.Approval, role string) (int, error) {
	if n == nil || n.sender == nil {
		return 0, nil
	}
	status, err := n.sender.Send(ctx, Message(a, role, n.moduleURL))
	if err != nil {
		return 0, err
	}
	switch status {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
		n.refused.Store(true)
	default:
		n.refused.Store(false)
	}
	return status, nil
}

// Key is the key of the notification of the approval id (a UUID): the
// same for the request and every daily run.
func Key(id string) string { return "finanzen-approval-" + id }

// year is the object of a closing: the year, digits only.
var year = regexp.MustCompile(`^[0-9]{4}$`)

// code is the code of an account, as accounts.code.
var code = regexp.MustCompile(`^[A-Z][A-Z0-9]{0,4}$`)

// Message is the notification of a to role; with moduleURL it leads to
// the page Approvals.
func Message(a store.Approval, role, moduleURL string) notify.Notification {
	until, err := time.Parse(time.RFC3339Nano, a.ExpiresAt)
	de, en := "", ""
	if err == nil {
		local := retention.Local(until)
		de = " Offen bis " + local.Format("02.01.2006") + "."
		en = " Open until " + local.Format(time.DateOnly) + "."
	}
	var text notify.Text
	switch {
	case a.Action == store.ActionReverse:
		text = notify.Text{
			"de": "Ein Storno wartet auf die Bestätigung durch eine zweite Person." + de,
			"en": "A reversal is waiting for confirmation by a second person." + en,
		}
	case a.Action == store.ActionFourEyesOff:
		text = notify.Text{
			"de": "Das Ausschalten des Vier-Augen-Prinzips wartet auf die Bestätigung durch eine zweite Person." + de,
			"en": "Switching off four eyes is waiting for confirmation by a second person." + en,
		}
	case a.Action == store.ActionCloseYear && year.MatchString(a.ObjectID):
		text = notify.Text{
			"de": "Der Jahresabschluss " + a.ObjectID + " wartet auf die Bestätigung durch eine zweite Person." + de,
			"en": "The closing of " + a.ObjectID + " is waiting for confirmation by a second person." + en,
		}
	case a.Action == store.ActionOpenCashBox && code.MatchString(a.CashBox):
		text = notify.Text{
			"de": "Das Öffnen der Festkasse " + a.CashBox + " wartet auf die Bestätigung durch eine zweite Person." + de,
			"en": "Opening the cash box " + a.CashBox + " is waiting for confirmation by a second person." + en,
		}
	case a.Action == store.ActionCloseCashBox && code.MatchString(a.CashBox):
		text = notify.Text{
			"de": "Das Schließen der Kasse " + a.CashBox + " wartet auf die Bestätigung durch eine zweite Person." + de,
			"en": "Closing the cash box " + a.CashBox + " is waiting for confirmation by a second person." + en,
		}
	case a.Action == store.ActionAccountChange && code.MatchString(a.ObjectID):
		text = notify.Text{
			"de": "Eine Änderung am Konto " + a.ObjectID + " wartet auf die Bestätigung durch eine zweite Person, die Bestätigen oder Einrichten darf." + de,
			"en": "A change of the account " + a.ObjectID + " is waiting for confirmation by a second person who may confirm or set up." + en,
		}
	case a.Action == store.ActionSettingChange && a.ObjectID == store.FieldNotifyRole:
		text = notify.Text{
			"de": "Eine Änderung der Einstellungen (Funktion für Benachrichtigungen) wartet auf die Bestätigung durch eine zweite Person." + de,
			"en": "A change of the settings (role for notifications) is waiting for confirmation by a second person." + en,
		}
	case a.Action == store.ActionCountDifference && code.MatchString(a.CashBox):
		text = notify.Text{
			"de": "Zählung der Kasse " + a.CashBox + " mit Differenz: Bitte prüfen und bestätigen (wer Buchen oder Bestätigen darf)." + de,
			"en": "Count of the cash box " + a.CashBox + " with a difference: please check and confirm (anyone who may book or confirm)." + en,
		}
	default:
		text = notify.Text{
			"de": "Eine Freigabe wartet auf die Bestätigung durch eine zweite Person." + de,
			"en": "An approval is waiting for confirmation by a second person." + en,
		}
	}
	msg := notify.Notification{
		Role: role, Kind: Kind, Importance: "normal", Key: Key(a.ID),
		Title: notify.Text{"de": "Freigabe wartet", "en": "Approval waiting"},
		Text:  text,
	}
	if moduleURL != "" {
		msg.URL = moduleURL + "/approvals"
	}
	return msg
}
