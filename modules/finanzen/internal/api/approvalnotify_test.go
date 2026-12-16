package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/approvalnotice"
	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
	"github.com/vereinos/vereinos/modules/finanzen/internal/notify"
)

// approvalMarker is the reason of the reversal in these tests; neither it
// nor amount, document number or subject may reach the notification.
const approvalMarker = "Grund QX7-Marker"

// approvalCase requests one action with four eyes on: prepare sets up
// the books, request sends the request and returns the answer and the
// markers the notification must not contain.
type approvalCase struct {
	name    string
	prepare func(t *testing.T) books
	request func(b books) (*httptest.ResponseRecorder, []string)
}

var approvalCases = []approvalCase{
	{
		name: "reverse",
		prepare: func(t *testing.T) books {
			b := newBooks(t)
			b.fourEyes(true)
			return b
		},
		request: func(b books) (*httptest.ResponseRecorder, []string) {
			e := b.book(b.income(b.bank.ID, "2026-11-20", 4242_17))[0]
			w := b.do(b.kasse, "POST", "/api/entries/"+e.ID+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": approvalMarker})
			return w, []string{"QX7", "424217", "4.242,17", "4242.17", e.DocNo, e.ID, "sub-kasse"}
		},
	},
	{
		name: "four eyes off",
		prepare: func(t *testing.T) books {
			b := newBooks(t)
			b.fourEyes(true)
			return b
		},
		request: func(b books) (*httptest.ResponseRecorder, []string) {
			return b.do(b.kasse, "PUT", "/api/settings", map[string]any{"small_business": true, "four_eyes": false}), []string{"sub-kasse"}
		},
	},
	{
		name: "close year",
		prepare: func(t *testing.T) books {
			b := newClosingBooks(t)
			b.fourEyes(true)
			return b.books
		},
		request: func(b books) (*httptest.ResponseRecorder, []string) {
			cb := closingBooks{books: b}
			c := cb.checklist()
			return b.do(b.kasse, "POST", "/api/years/2025/close", cb.closeBody(c.ChecklistSHA256, 30_000)), []string{"sub-kasse", "30000", "300,00", c.ChecklistSHA256}
		},
	},
	{
		name: "open cash box",
		prepare: func(t *testing.T) books {
			b := newBooks(t)
			b.fourEyes(true)
			return b
		},
		request: func(b books) (*httptest.ResponseRecorder, []string) {
			w := b.do(b.kasse, "POST", "/api/festkassen", map[string]any{"code": "F7", "name": approvalMarker, "from_account_id": b.bank.ID,
				"amount_cents": 4242_17, "booked_on": "2026-11-25"})
			return w, []string{"QX7", "424217", "4.242,17", "4242.17", b.bank.ID, "B1", "Girokonto", "sub-kasse"}
		},
	},
	{
		name: "close cash box",
		prepare: func(t *testing.T) books {
			b := newBooks(t)
			box := b.openFest("F7", 4242_17, "2026-11-25").Account
			b.count(box.ID, "2026-11-25", 4242_17)
			b.fourEyes(true)
			return b
		},
		request: func(b books) (*httptest.ResponseRecorder, []string) {
			id := b.query(`SELECT id FROM accounts WHERE code = 'F7'`).(string)
			w := b.do(b.kasse, "POST", "/api/accounts/"+id+"/close", map[string]any{"to_account_id": b.bank.ID, "day": "2026-11-25"})
			return w, []string{"Sommerfest", "424217", "4.242,17", "4242.17", id, b.bank.ID, "B1", "Girokonto", "sub-kasse"}
		},
	},
}

// requested is what the answers 202 share.
type requested struct {
	Approval struct {
		ID     string `json:"id"`
		Action string `json:"action"`
		State  string `json:"state"`
	} `json:"approval"`
	Notified *bool `json:"notified"`
}

func approvalNotes(c *fakecore.Core) []fakecore.Notification {
	var out []fakecore.Notification
	for _, n := range c.Notifications() {
		if n.Kind == approvalnotice.Kind {
			out = append(out, n)
		}
	}
	return out
}

// TestApprovalNotification: after each of the requests exactly one
// finanzen.approval goes to notify_role with the key of the approval and
// the link to Approvals; no reason, amount, document number or subject
// in it, and notified is true (F4d-v AK 2).
func TestApprovalNotification(t *testing.T) {
	for _, tc := range approvalCases {
		t.Run(tc.name, func(t *testing.T) {
			b := tc.prepare(t)
			w, markers := tc.request(b)
			mustStatus(t, w, http.StatusAccepted)
			got := decodeBody[requested](t, w)
			if got.Notified == nil || !*got.Notified || got.Approval.State != "PENDING" {
				t.Fatalf("%s", w.Body.String())
			}
			notes := approvalNotes(b.core)
			if len(notes) != 1 {
				t.Fatalf("%d notifications: %+v", len(notes), notes)
			}
			n := notes[0]
			if n.To.Role != "vorstand" || n.To.Subject != "" || n.Importance != "normal" || n.Key != "finanzen-approval-"+got.Approval.ID ||
				n.URL != moduleURL+"/approvals" || n.Title["de"] != "Freigabe wartet" || n.Title["en"] != "Approval waiting" ||
				!strings.Contains(n.Text["de"], "Offen bis ") || !strings.Contains(n.Text["en"], "Open until ") {
				t.Fatalf("%+v", n)
			}
			raw, err := json.Marshal(n)
			if err != nil {
				t.Fatal(err)
			}
			if code := map[string]string{"open cash box": "F7", "close cash box": "F7"}[tc.name]; code != "" &&
				(!strings.Contains(n.Text["de"], "Festkasse "+code) && !strings.Contains(n.Text["de"], "Kasse "+code) || !strings.Contains(n.Text["en"], "cash box "+code)) {
				t.Errorf("text without the code: %+v", n.Text)
			}
			for _, m := range markers {
				if m != "" && strings.Contains(string(raw), m) {
					t.Errorf("notification holds %q: %s", m, raw)
				}
			}
		})
	}
}

// TestApprovalNotificationFails: a core answering 500 or 400, one that
// hangs beyond the time limit and a module without notifier leave the
// request 202 with the approval stored and notified false; the log has
// route and status only (F4d-v AK 3).
func TestApprovalNotificationFails(t *testing.T) {
	type mode struct {
		name string
		set  func(b books) (release func())
		want []string
	}
	modes := []mode{
		{"500", func(b books) func() { b.core.SetNotifyStatus(http.StatusInternalServerError); return func() {} }, []string{`"approval notification refused"`, `"status":500`}},
		{"400", func(b books) func() { b.core.SetNotifyStatus(http.StatusBadRequest); return func() {} }, []string{`"approval notification refused"`, `"status":400`}},
		{"no notifier", func(b books) func() { b.srv.approvals = approvalnotice.New(nil, moduleURL); return func() {} }, nil},
	}
	run := func(t *testing.T, tc approvalCase, m mode) {
		b := tc.prepare(t)
		release := m.set(b)
		defer release()
		start := time.Now()
		w, _ := tc.request(b)
		mustStatus(t, w, http.StatusAccepted)
		if d := time.Since(start); d > notify.CallTimeout+3*time.Second {
			t.Fatalf("took %v", d)
		}
		got := decodeBody[requested](t, w)
		if got.Notified == nil || *got.Notified {
			t.Fatalf("%s", w.Body.String())
		}
		if s := b.query(`SELECT state FROM approvals WHERE id = ?`, got.Approval.ID); s != "PENDING" {
			t.Fatalf("approval %v", s)
		}
		logs := b.logs.String()
		if strings.Contains(logs, got.Approval.ID) || strings.Contains(logs, "wartet") || strings.Contains(logs, "vorstand") ||
			strings.Contains(logs, approvalMarker) {
			t.Fatalf("log: %s", logs)
		}
		for _, want := range m.want {
			if !strings.Contains(logs, want) {
				t.Fatalf("log without %s: %s", want, logs)
			}
		}
	}
	for _, tc := range approvalCases {
		for _, m := range modes {
			t.Run(tc.name+"/"+m.name, func(t *testing.T) { run(t, tc, m) })
		}
	}
	// Once, it waits for the time limit.
	t.Run("reverse/hangs", func(t *testing.T) {
		run(t, approvalCases[0], mode{"hangs", func(b books) func() { return b.core.HoldNotify() }, []string{`"msg":"approval notification failed","route":"POST /api/entries/{id}/reverse"`}})
	})
}

// TestMeApprovalNotice: approval_notice of GET /api/me is false after the
// core refused finanzen.approval with 400 and without notifier, true again
// after a 202 (F4d-v AK 5).
func TestMeApprovalNotice(t *testing.T) {
	notice := func(b books) bool {
		t.Helper()
		w := b.do(b.kasse, "GET", "/api/me", nil)
		mustStatus(t, w, http.StatusOK)
		var me struct {
			ApprovalNotice *bool `json:"approval_notice"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &me); err != nil || me.ApprovalNotice == nil {
			t.Fatalf("%s", w.Body.String())
		}
		return *me.ApprovalNotice
	}
	b := newBooks(t)
	if !notice(b) {
		t.Fatal("false before any answer")
	}
	b.fourEyes(true)
	b.core.SetNotifyStatus(http.StatusBadRequest)
	e := b.book(b.income(b.bank.ID, "2026-11-20", 100))[0]
	first := b.requestReverse(b.kasse, e.ID)
	if notice(b) {
		t.Fatal("true after 400")
	}
	// A 500 is no refusal.
	b.core.SetNotifyStatus(http.StatusInternalServerError)
	mustStatus(t, b.do(b.kasse, "POST", "/api/approvals/"+first.ID+"/cancel", confirmed), http.StatusOK)
	b.requestReverse(b.kasse, e.ID)
	if !notice(b) {
		t.Fatal("false after 500")
	}
	b.core.SetNotifyStatus(http.StatusBadRequest)
	b.fourEyes(false)
	if notice(b) {
		t.Fatal("true after 400")
	}
	b.core.SetNotifyStatus(0)
	b.fourEyes(true)
	other := b.book(b.income(b.bank.ID, "2026-11-21", 100))[0]
	b.requestReverse(b.kasse, other.ID)
	if !notice(b) {
		t.Fatal("false after 202")
	}
	b.srv.approvals = approvalnotice.New(nil, moduleURL)
	if notice(b) {
		t.Fatal("true without notifier")
	}
}
