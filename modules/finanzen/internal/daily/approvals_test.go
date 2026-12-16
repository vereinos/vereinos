package daily

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/approvalnotice"
	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// approvalReason must reach neither the notification nor the log.
const approvalReason = "Hilde zahlte doppelt QX7"

// approvalBooks requests a reversal in every state: one expires (asked
// on 2026-11-10), one stays PENDING, the others are confirmed, declined
// and withdrawn; today is 2026-11-18. It returns the PENDING one.
func approvalBooks(t *testing.T) (*env, store.Approval) {
	t.Helper()
	ctx := context.Background()
	e := newEnv(t, "2026-11-10")
	request := func(day string) store.Approval {
		t.Helper()
		entry := e.book(day)[0]
		a, err := e.store.RequestReverse(ctx, entry.ID, day, approvalReason, "sub-kasse")
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	request("2026-11-10")
	e.setDay("2026-11-18")
	pending := request("2026-11-14")
	confirmed := request("2026-11-15")
	if _, err := e.store.ConfirmApproval(ctx, confirmed.ID, confirmed.PayloadSHA256, "sub-zweite"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.CancelApproval(ctx, request("2026-11-16").ID, "sub-zweite"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.CancelApproval(ctx, request("2026-11-17").ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	// Four eyes goes on last: book creates its cash boxes directly, which
	// four eyes would turn into approvals (F4d-vi); a request does not
	// read the switch.
	if _, _, err := e.store.PutSettings(ctx, store.SettingsInput{SmallBusiness: ptr(true), FourEyes: ptr(true)}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	for state, want := range map[string]int{"PENDING": 1, "CONFIRMED": 1, "DECLINED": 1, "WITHDRAWN": 1} {
		if n := e.count(`SELECT count(*) FROM approvals WHERE state = '` + state + `'`); n != want {
			t.Fatalf("%s: %d", state, n)
		}
	}
	return e, pending
}

func (e *env) approvalNotes() []fakecore.Notification {
	var out []fakecore.Notification
	for _, n := range e.core.Notifications() {
		if n.Kind == approvalnotice.Kind {
			out = append(out, n)
		}
	}
	return out
}

// TestNotifyApprovals: every run sends the PENDING approval again under
// the same key, the expired, confirmed, declined and withdrawn ones not;
// with a core that drops a known key two runs leave one notification.
// The log has counts only (F4d-v AK 4).
func TestNotifyApprovals(t *testing.T) {
	t.Run("same key", func(t *testing.T) {
		e, pending := approvalBooks(t)
		ap := approvalnotice.New(e.send, "https://finanzen.verein.example")
		for range 2 {
			Run(context.Background(), e.store, e.send, ap, e.log)
		}
		if n := e.count(`SELECT count(*) FROM approvals WHERE state = 'EXPIRED'`); n != 1 {
			t.Fatalf("%d expired", n)
		}
		notes := e.approvalNotes()
		if len(notes) != 2 {
			t.Fatalf("%d notifications: %+v", len(notes), notes)
		}
		for _, n := range notes {
			if n.Key != "finanzen-approval-"+pending.ID || n.To.Role != "vorstand" || n.URL != "https://finanzen.verein.example/approvals" ||
				strings.Contains(n.Text["de"], "QX7") || n.Text["de"] != "Ein Storno wartet auf die Bestätigung durch eine zweite Person. Offen bis 25.11.2026." {
				t.Fatalf("%+v", n)
			}
		}
		logs := e.logs.String()
		if strings.Count(logs, `"msg":"finanzen: approval notifications","sent":1,"failed":0`) != 2 || strings.Contains(logs, pending.ID) ||
			strings.Contains(logs, "QX7") || strings.Contains(logs, "sub-kasse") {
			t.Fatalf("log: %s", logs)
		}
	})
	t.Run("dedup", func(t *testing.T) {
		e, _ := approvalBooks(t)
		e.core.DedupNotify()
		ap := approvalnotice.New(e.send, "")
		for range 2 {
			Run(context.Background(), e.store, e.send, ap, e.log)
		}
		if notes := e.approvalNotes(); len(notes) != 1 || notes[0].URL != "" {
			t.Fatalf("%+v", notes)
		}
	})
	t.Run("refused", func(t *testing.T) {
		e, _ := approvalBooks(t)
		e.core.SetNotifyStatus(http.StatusBadRequest)
		ap := approvalnotice.New(e.send, "")
		Run(context.Background(), e.store, e.send, ap, e.log)
		if ap.Reaches() || !strings.Contains(e.logs.String(), `"msg":"finanzen: approval notifications","sent":0,"failed":1`) {
			t.Fatalf("reaches %v, log %s", ap.Reaches(), e.logs.String())
		}
		e.core.SetNotifyStatus(0)
		Run(context.Background(), e.store, e.send, ap, e.log)
		if !ap.Reaches() {
			t.Fatal("not reaching after 202")
		}
	})
	t.Run("without notifier", func(t *testing.T) {
		e, _ := approvalBooks(t)
		Run(context.Background(), e.store, nil, approvalnotice.New(nil, ""), e.log)
		Run(context.Background(), e.store, nil, nil, e.log)
		if notes := e.approvalNotes(); len(notes) != 0 {
			t.Fatalf("%+v", notes)
		}
	})
}
